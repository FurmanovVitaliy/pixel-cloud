package panel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/hubadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const vpsConf = `[Interface]
Address = 10.0.0.1/24
ListenPort = 51820
PrivateKey = %s
`

const readConf = "cat /etc/wireguard/wg0.conf"

// fakeVPS is a fake VPS whose wg0.conf keeps what was written to it.
type fakeVPS struct{ *fakeSSH }

func (v fakeVPS) Run(ctx context.Context, command string, stdin io.Reader, stdout, stderr io.Writer) error {
	if err := v.fakeSSH.Run(ctx, command, stdin, stdout, stderr); err != nil {
		return err
	}

	if strings.HasPrefix(command, "umask 077; f='/etc/wireguard/wg0.conf'") {
		v.Answers[readConf] = string(v.Stdin[command])
	}

	return nil
}

// withVPS points the panel at a fake VPS holding a WireGuard configuration.
func withVPS(t *testing.T, p *testPanel) *fakeSSH {
	t.Helper()
	fake := &fakeSSH{Answers: map[string]string{readConf: strings.Replace(vpsConf, "%s", publicKey(t), 1)}}
	p.s.shell = func() (ssh.Shell, error) { return fakeVPS{fake}, nil }

	return fake
}

// waiting puts a station that spent an install code in a fake hub.
func waiting(t *testing.T, p *testPanel, names ...string) *fakeHub {
	t.Helper()

	hub := &fakeHub{}
	for _, name := range names {
		hub.enrolled = append(hub.enrolled, hubadmin.Enrolled{
			ID: "id-" + name, Name: name, Username: "bob", WireGuard: publicKey(t), State: hubadmin.EnrollPending,
			Identity: publicKey(t), Fingerprint: "sha-256 " + strings.Repeat("AB:", 31) + "CD",
		})
	}

	withHub(p, hub, nil)

	return hub
}

// Accepting puts the peer on the VPS and then tells the hub where the station is.
func TestAccept_AddsThePeerThenTellsTheHub(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	hub := waiting(t, p, "alice-pc")

	assert.Contains(t, p.do(httptestGet(t, "/")).Body.String(), "Waiting for you")

	body := p.post("/stations/accept", url.Values{"id": {"id-alice-pc"}}).Body.String()

	assert.Contains(t, fake.Commands, "wg set wg0 peer "+hub.enrolled[0].WireGuard+" allowed-ips 10.0.0.2/32")
	assert.Contains(t, body, "added to the VPS")
	require.Contains(t, hub.accepted, "id-alice-pc")
	assert.Equal(t, "10.0.0.2", hub.accepted["id-alice-pc"].Address)
	assert.NotEmpty(t, hub.accepted["id-alice-pc"].HubCA)
	assert.NotEmpty(t, hub.accepted["id-alice-pc"].StationCert, "the hub gets the owner's certificate of the station")
}

// The owner trusts a station with the players' Steam sign-in on accept or later, and stops; the
// word is in the certificate the owner signs.
func TestAccept_TrustedAndAgain(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	withVPS(t, p)
	hub := waiting(t, p, "alice-pc", "bob-pc")

	p.post("/stations/accept", url.Values{"id": {"id-alice-pc"}, "trusted": {"on"}})
	p.post("/stations/accept", url.Values{"id": {"id-bob-pc"}})

	trusted := func(i int) bool {
		t.Helper()

		e := hub.enrolled[i]
		ok, err := p.dir.StationTrusted(e.StationCert, e.Name, e.Identity, e.Fingerprint)
		require.NoError(t, err)

		return ok
	}
	assert.True(t, trusted(0))
	assert.False(t, trusted(1))
	assert.Contains(t, p.do(httptestGet(t, "/")).Body.String(), ">trusted</span>")

	body := p.post("/stations/trust", url.Values{"id": {"id-bob-pc"}, "trusted": {"1"}}).Body.String()
	assert.Contains(t, body, "bob-pc is trusted")
	assert.True(t, trusted(1))

	body = p.post("/stations/trust", url.Values{"id": {"id-alice-pc"}, "trusted": {"0"}}).Body.String()
	assert.Contains(t, body, "alice-pc is no longer trusted")
	assert.False(t, trusted(0))
}

// Only an accepted station has a certificate to sign again.
func TestTrust_RefusesAWaitingStation(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	hub := waiting(t, p, "alice-pc")

	body := p.post("/stations/trust", url.Values{"id": {"id-alice-pc"}, "trusted": {"1"}}).Body.String()
	assert.Contains(t, body, "not accepted")
	assert.Empty(t, hub.enrolled[0].StationCert)
}

// A station without an identity key, from an older installer, is not accepted: nothing to certify.
func TestAccept_RefusesAStationWithoutAnIdentity(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	hub := waiting(t, p, "alice-pc")
	hub.enrolled[0].Identity = ""

	body := p.post("/stations/accept", url.Values{"id": {"id-alice-pc"}}).Body.String()

	assert.Contains(t, body, "installed again")
	assert.Empty(t, fake.Commands, "no peer on the VPS")
	assert.Empty(t, hub.accepted)
}

// A VPS that does not answer leaves the hub untold; accepting again keeps the same address.
func TestAccept_PeerFailureTellsTheHubNothing(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	hub := waiting(t, p, "alice-pc")
	fake.Fail = map[string]error{readConf: errors.New("ssh: connect to host 10.0.0.1 port 22: No route to host")}

	body := p.post("/stations/accept", url.Values{"id": {"id-alice-pc"}}).Body.String()
	assert.Contains(t, body, "No route to host")
	assert.Contains(t, body, "not accepted yet")
	assert.Empty(t, hub.accepted)

	fake.Fail = nil

	p.post("/stations/accept", url.Values{"id": {"id-alice-pc"}})
	assert.Equal(t, "10.0.0.2", hub.accepted["id-alice-pc"].Address)

	reg, err := p.dir.Registry()
	require.NoError(t, err)
	assert.Len(t, reg.Stations, 1)
}

// Without a VPS in the settings the panel says how to add the peer by hand.
func TestAccept_WithoutVPSKeepsTheHint(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	waiting(t, p, "alice-pc")
	p.s.shell = func() (ssh.Shell, error) { return nil, ownerdir.ErrNoVPS }
	body := p.post("/stations/accept", url.Values{"id": {"id-alice-pc"}}).Body.String()
	assert.Contains(t, body, "docs/deploy/vps.md")
}

// Banning an accepted station takes its peer off the VPS, out of the register and out of the hub.
func TestBan_Accepted(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	hub := waiting(t, p, "bob-pc")
	p.post("/stations/accept", url.Values{"id": {"id-bob-pc"}})

	body := p.post("/stations/ban", url.Values{"id": {"id-bob-pc"}}).Body.String()

	assert.Contains(t, fake.Commands, "wg set wg0 peer "+hub.enrolled[0].WireGuard+" remove")
	assert.Contains(t, body, "bob-pc banned")
	assert.Equal(t, []string{"id-bob-pc"}, hub.banned)

	reg, err := p.dir.Registry()
	require.NoError(t, err)
	assert.True(t, reg.Stations[0].Revoked)

	_, err = p.dir.Admit(hub.enrolled[0].Name, hub.enrolled[0].WireGuard, p.s.toOut)
	assert.ErrorContains(t, err, "banned", "the same key is not let in again")
}

// A waiting station is banned in the hub alone: it never had a peer.
func TestBan_Waiting(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	hub := waiting(t, p, "bob-pc")

	p.post("/stations/ban", url.Values{"id": {"id-bob-pc"}})
	assert.Equal(t, []string{"id-bob-pc"}, hub.banned)
	assert.Empty(t, fake.Commands)
}

// A station issued by a ticket (the older flow) is revoked by name.
func TestRevoke_TicketStation(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	withHub(p, &fakeHub{}, nil)
	issueStation(t, p, "old-pc")
	_, err := vps.RemotePeerAdd(t.Context(), fakeVPS{fake}, mustRead(t, p, "old-pc.peer"))
	require.NoError(t, err)

	body := p.post("/stations/revoke", url.Values{"name": {"old-pc"}}).Body.String()
	assert.Contains(t, body, "removed from the VPS")

	reg, err := p.dir.Registry()
	require.NoError(t, err)
	assert.True(t, reg.Stations[0].Revoked)
}

// A banned station is removed from the register and its record from the hub; an accepted one stays.
func TestForget_Banned(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	withVPS(t, p)
	hub := waiting(t, p, "bob-pc")
	p.post("/stations/accept", url.Values{"id": {"id-bob-pc"}})

	p.post("/stations/forget", url.Values{"name": {"bob-pc"}, "id": {"id-bob-pc"}})
	reg, err := p.dir.Registry()
	require.NoError(t, err)
	require.Len(t, reg.Stations, 1, "an accepted station is not removed")

	p.post("/stations/ban", url.Values{"id": {"id-bob-pc"}})
	body := p.post("/stations/forget", url.Values{"name": {"bob-pc"}, "id": {"id-bob-pc"}}).Body.String()
	assert.Contains(t, body, "bob-pc is removed from the register")
	assert.Empty(t, hub.enrolled)

	reg, err = p.dir.Registry()
	require.NoError(t, err)
	assert.Empty(t, reg.Stations)
	assert.Len(t, reg.Retired, 1)
}

func mustRead(t *testing.T, p *testPanel, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(p.dir.Path(), outDir, name))
	require.NoError(t, err)

	return data
}

func TestSettings_SavedFromThePage(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	res := p.post("/settings", url.Values{
		"vps": {"root@192.0.2.1"}, "restic": {"/srv/alice/backups"},
		"keep_daily": {"7"}, "keep_weekly": {"4"}, "keep_monthly": {"6"},
	})
	require.Equal(t, http.StatusOK, res.Code)

	s, err := p.dir.Settings()
	require.NoError(t, err)
	assert.Equal(t, registry.Settings{VPS: "root@192.0.2.1", Restic: "/srv/alice/backups", KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 6}, s)

	res = p.post("/settings", url.Values{"vps": {"-oProxyCommand=x"}, "keep_daily": {"7"}, "keep_weekly": {"4"}, "keep_monthly": {"6"}})
	assert.Contains(t, res.Body.String(), "user@address")

	s, err = p.dir.Settings()
	require.NoError(t, err)
	assert.Equal(t, "root@192.0.2.1", s.VPS)
}

func TestSettings_PasswordNeverRendered(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	res := p.post("/settings/restic-password", url.Values{"password": {"correct horse battery"}})
	require.Equal(t, http.StatusOK, res.Code)
	assert.True(t, p.dir.HasResticPassword())
	page := p.do(httptestGet(t, "/settings")).Body.String()
	assert.NotContains(t, page, "correct horse battery")
	assert.Contains(t, page, "is set")

	entries, err := p.s.journal.last(10)
	require.NoError(t, err)

	for _, e := range entries {
		assert.NotContains(t, e.Error+e.File, "correct horse")
	}
}

func TestUnlock_JournalHasNoPassphrase(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	fake.Answers["mountpoint -q /srv/pixel-cloud && echo unlocked || echo locked"] = "locked\n"
	fake.Answers["pixel-cloud-unlock --stdin"] = "<b>auth</b> running\n"

	page := p.do(httptestGet(t, "/vps")).Body.String()
	assert.Contains(t, page, "locked")

	res := p.post("/vps/unlock", url.Values{"passphrase": {"open sesame"}})
	body := res.Body.String()

	assert.Equal(t, []byte("open sesame"), fake.Stdin["pixel-cloud-unlock --stdin"])
	assert.Contains(t, body, "&lt;b&gt;auth&lt;/b&gt; running", "what the VPS prints is shown as text")
	assert.NotContains(t, body, "open sesame")

	entries, err := p.s.journal.last(10)
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	assert.Equal(t, "unlock", entries[0].Action)

	for _, e := range entries {
		assert.NotContains(t, e.Error+e.File+e.Station, "open sesame")
	}
}

func TestVPSPage_WhenTheVPSDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	fake.Fail = map[string]error{"mountpoint -q /srv/pixel-cloud && echo unlocked || echo locked": errors.New("No route to host")}
	res := p.do(httptestGet(t, "/vps"))
	assert.Equal(t, http.StatusOK, res.Code)
	assert.Contains(t, res.Body.String(), "No route to host")
	assert.Contains(t, res.Body.String(), "</html>", "the page renders to the end")
}

// Without a restic repository the backup page says what to set, and warns there is no backup.
func TestBackupPage_NotSetUp(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	res := p.do(httptestGet(t, "/backup"))
	require.Equal(t, http.StatusOK, res.Code)
	body := res.Body.String()
	assert.Contains(t, body, "no restic repository in the settings")
	assert.Contains(t, body, "</html>")
}

// A number that does not read is refused, not taken as 0: forget --prune would drop the
// snapshots it no longer keeps (review I4).
func TestSettings_RefusesANumberThatDoesNotRead(t *testing.T) {
	t.Parallel()

	p := newPanel(t)
	for _, weekly := range []string{"", "8 weeks", "-1"} {
		res := p.post("/settings", url.Values{"keep_daily": {"14"}, "keep_weekly": {weekly}, "keep_monthly": {"12"}})
		assert.Contains(t, res.Body.String(), "weekly", weekly)

		s, err := p.dir.Settings()
		require.NoError(t, err)
		assert.Equal(t, 8, s.KeepWeekly, "%q left the saved value", weekly)
	}
}
