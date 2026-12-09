package panel

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/hubadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeHub struct {
	stations []hubadmin.LiveStation
	sessions []hubadmin.PlaySession
	stopped  []string
	saves    map[int64][]hubadmin.SavesVersion
	restored []int64
	playing  int64
	enrolled []hubadmin.Enrolled
	accepted map[string]ownerdir.Admission
	banned   []string
	reports  []hubadmin.SessionReport
}

func (f *fakeHub) SessionReports(context.Context) ([]hubadmin.SessionReport, error) {
	return f.reports, nil
}

func (f *fakeHub) SessionReport(_ context.Context, id string) (hubadmin.SessionReport, error) {
	for i := range f.reports {
		if f.reports[i].ID == id {
			return f.reports[i], nil
		}
	}

	return hubadmin.SessionReport{}, errors.New("no such report")
}

func (f *fakeHub) Enrolled(context.Context) ([]hubadmin.Enrolled, error) { return f.enrolled, nil }

func (f *fakeHub) AcceptStation(_ context.Context, id string, a ownerdir.Admission) error {
	if f.accepted == nil {
		f.accepted = map[string]ownerdir.Admission{}
	}

	f.accepted[id] = a

	for i := range f.enrolled {
		if f.enrolled[i].ID == id {
			f.enrolled[i].State, f.enrolled[i].Address = hubadmin.EnrollAccepted, a.Address
			f.enrolled[i].StationCert = a.StationCert
		}
	}

	return nil
}

func (f *fakeHub) CertifyStation(_ context.Context, id string, cert []byte) error {
	for i := range f.enrolled {
		if f.enrolled[i].ID == id && f.enrolled[i].State == hubadmin.EnrollAccepted {
			f.enrolled[i].StationCert = cert
			return nil
		}
	}

	return status.Error(codes.FailedPrecondition, "the station is not accepted")
}

func (f *fakeHub) ForgetStation(_ context.Context, id string) error {
	f.enrolled = slices.DeleteFunc(f.enrolled, func(e hubadmin.Enrolled) bool { return e.ID == id })
	return nil
}

func (f *fakeHub) BanStation(_ context.Context, id string) error {
	f.banned = append(f.banned, id)

	for i := range f.enrolled {
		if f.enrolled[i].ID == id {
			f.enrolled[i].State = hubadmin.EnrollBanned
		}
	}

	return nil
}

func (f *fakeHub) Stations(context.Context) ([]hubadmin.LiveStation, error) { return f.stations, nil }

func (f *fakeHub) PlaySessions(context.Context) ([]hubadmin.PlaySession, error) {
	return f.sessions, nil
}
func (f *fakeHub) DeleteSaves(context.Context, int64) error { return nil }
func (f *fakeHub) SavesVersions(_ context.Context, id int64) ([]hubadmin.SavesVersion, error) {
	return f.saves[id], nil
}

func (f *fakeHub) RestoreSaves(_ context.Context, id, version int64) (int64, error) {
	if f.playing == id {
		return 0, status.Error(codes.FailedPrecondition, "the player's play session is still open")
	}

	f.restored = append(f.restored, version)

	return version + 1, nil
}

func (f *fakeHub) StopPlaySession(_ context.Context, id string) error {
	f.stopped = append(f.stopped, id)
	return nil
}

func withHub(p *testPanel, hub hubClient, err error) {
	p.s.hub = func(context.Context) (hubClient, error) { return hub, err }
}

func issueStation(t *testing.T, p *testPanel, name string) {
	t.Helper()
	_, err := p.dir.Admit(name, publicKey(t), p.s.toOut)
	require.NoError(t, err)
}

// The register's station shows what the hub knows of it, found by its address in the tunnel;
// a station the register does not know is shown apart.
func TestStations_JoinsLiveByAddress(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	issueStation(t, p, "alice-pc") // 10.0.0.2
	withHub(p, &fakeHub{stations: []hubadmin.LiveStation{
		{Name: "brave-otter", Address: "10.0.0.2", ConnectedSince: time.Now().Add(-time.Hour), CPU: 37, PlayerSlots: 2, Games: 5, Connected: true},
		{Name: "lost-fox", Address: "10.0.0.9", Connected: true},
	}}, nil)

	body := p.do(httptestGet(t, "/")).Body.String()
	assert.Contains(t, body, "brave-otter")
	assert.Contains(t, body, "37%")
	assert.Contains(t, body, "Not in the register")
	assert.Contains(t, body, "10.0.0.9")
	assert.NotContains(t, body, "has not taken")
}

// A station whose stream ended is shown as gone, and a station
// back under a new hub name is the one shown live; the old entry is listed, not dropped
// (review I-1).
func TestStations_DisconnectedAndBack(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	issueStation(t, p, "alice-pc")

	withHub(p, &fakeHub{stations: []hubadmin.LiveStation{{Name: "brave-otter", Address: "10.0.0.2"}}}, nil)
	body := p.do(httptestGet(t, "/")).Body.String()
	assert.Contains(t, body, "disconnected")

	withHub(p, &fakeHub{stations: []hubadmin.LiveStation{
		{Name: "brave-otter", Address: "10.0.0.2"},
		{Name: "calm-heron", Address: "10.0.0.2", CPU: 41, Connected: true},
	}}, nil)
	body = p.do(httptestGet(t, "/")).Body.String()
	assert.Contains(t, body, "calm-heron")
	assert.Contains(t, body, "41%")
	assert.Contains(t, body, "brave-otter", "the old entry is still shown")
}

// Without the hub the register still shows, with why the live state is missing.
func TestStations_HubDown(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	issueStation(t, p, "alice-pc")
	withHub(p, nil, errors.New("the forward to the VPS ended: Connection refused"))

	res := p.do(httptestGet(t, "/"))
	require.Equal(t, http.StatusOK, res.Code)
	assert.Contains(t, res.Body.String(), "alice-pc")
	assert.Contains(t, res.Body.String(), "Connection refused")
	assert.Contains(t, res.Body.String(), "</html>")
}

func TestSessions_Stop(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	issueStation(t, p, "alice-pc")

	hub := &fakeHub{
		stations: []hubadmin.LiveStation{{Name: "brave-otter", Address: "10.0.0.2"}},
		sessions: []hubadmin.PlaySession{{ID: "2b5a6f2e-0000-4000-8000-000000000001", PlayerID: 7, GameName: "Elden Ring", Station: "brave-otter", Started: time.Now()}},
	}
	withHub(p, hub, nil)

	page := p.do(httptestGet(t, "/sessions")).Body.String()
	assert.Contains(t, page, "Elden Ring")
	assert.Contains(t, page, "alice-pc", "the station by the register's name")

	res := p.post("/sessions/stop", url.Values{"id": {"2b5a6f2e-0000-4000-8000-000000000001"}})
	require.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, []string{"2b5a6f2e-0000-4000-8000-000000000001"}, hub.stopped)

	entries, err := p.s.journal.last(1)
	require.NoError(t, err)
	assert.Equal(t, "stop-session", entries[0].Action)

	res = p.post("/sessions/stop", url.Values{"id": {"not-an-id"}})
	assert.Contains(t, res.Body.String(), "no such")
	assert.Len(t, hub.stopped, 1)
}

type fakeConn struct{ closed bool }

func (c *fakeConn) Alive() bool  { return !c.closed }
func (c *fakeConn) Close() error { c.closed = true; return nil }

// An answer of the service keeps the shared connection; a call failed on the way drops it.
func TestConnCache_ForgetsOnlyTransportErrors(t *testing.T) {
	t.Parallel()

	conn := &fakeConn{}
	c := &connCache[*fakeConn]{dial: func(context.Context) (*fakeConn, error) { return conn, nil }}
	_, err := c.get(context.Background())
	require.NoError(t, err)

	c.forget(status.Error(codes.NotFound, "no such login"))
	c.forget(status.Error(codes.FailedPrecondition, "the last ADMIN"))
	assert.False(t, conn.closed)

	c.forget(status.Error(codes.Unavailable, "connection refused"))
	assert.True(t, conn.closed)
}

// The owner sees a player's copies in the hub and makes an older one the newest; the journal
// names the player by id.
func TestSaves_ListAndRestore(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	at := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	hub := &fakeHub{saves: map[int64][]hubadmin.SavesVersion{
		7: {
			{Version: at.Add(time.Hour).UnixNano(), Stored: at.Add(time.Hour), Size: 900},
			{Version: at.UnixNano(), Stored: at, Size: 800},
		},
	}}
	p.s.hub = func(context.Context) (hubClient, error) { return hub, nil }

	body := p.do(httptestGet(t, "/users/saves?id=7")).Body.String()
	assert.Contains(t, body, "newest")
	assert.Contains(t, body, "800 B")
	assert.Equal(t, 1, strings.Count(body, "Make newest"), "the newest is not offered")

	body = p.post("/users/saves/restore", url.Values{"id": {"7"}, "version": {strconv.FormatInt(at.UnixNano(), 10)}}).Body.String()
	assert.Contains(t, body, "newest again")
	assert.Equal(t, []int64{at.UnixNano()}, hub.restored)
	assert.Contains(t, journalText(t, p), `"action":"restore-saves","user":7`)

	hub.playing = 7
	body = p.post("/users/saves/restore", url.Values{"id": {"7"}, "version": {strconv.FormatInt(at.UnixNano(), 10)}}).Body.String()
	assert.Contains(t, body, "still open")
}

// The owner sees the stations' reports of failed sessions by the register's names, and one with
// the ends of its logs.
func TestReports_ListAndOpen(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	issueStation(t, p, "alice-pc")

	id := "brave-otter/1796000000000-2b5a6f2e-0000-4000-8000-000000000001"
	hub := &fakeHub{
		stations: []hubadmin.LiveStation{{Name: "brave-otter", Address: "10.0.0.2"}},
		reports: []hubadmin.SessionReport{{
			ID: id, Station: "brave-otter", SessionID: "2b5a6f2e-0000-4000-8000-000000000001", Game: "The Witcher 2",
			Reason: "exit", ExitCode: 139, At: time.Now(), Ran: 4 * time.Second,
			Versions: map[string]string{"gpu_driver": "amdgpu"}, Files: []hubadmin.ReportFile{{Name: "session.log", Tail: "gamescope: <crash>"}},
		}},
	}
	withHub(p, hub, nil)

	page := p.do(httptestGet(t, "/reports")).Body.String()
	assert.Contains(t, page, "The Witcher 2")
	assert.Contains(t, page, "alice-pc")
	assert.Contains(t, page, "code 139")
	assert.Contains(t, page, `href="/reports/`+id+`"`)

	one := p.do(httptestGet(t, "/reports/"+id)).Body.String()
	assert.Contains(t, one, "amdgpu")
	assert.Contains(t, one, "gamescope: &lt;crash&gt;", "a log is text, not markup")

	assert.Equal(t, http.StatusNotFound, p.do(httptestGet(t, "/reports/brave-otter/not-an-id")).Code)
}
