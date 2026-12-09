package install

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
)

// siteURL is the site the station enrolls through, set when the owner builds the binary:
// -ldflags "-X .../internal/install.siteURL=https://site.example"; -site overrides it.
var siteURL string

// enrollPath keeps what a station waiting for the owner needs to go on after an interruption:
// running install again picks the wait up instead of spending a new code.
const enrollPath = etcDir + "/enroll.json"

// pollInterval is how often a waiting station asks whether the owner accepted it.
var pollInterval = 10 * time.Second

// enrollment is a station that spent its code.
type enrollment struct {
	Site  string `json:"site"`
	Name  string `json:"name"`
	Token string `json:"token"`
	// Answers are the owner's answers to the questions, so a later install that picks the wait
	// up does not ask them again; absent in a wait an older installer left.
	Answers *answers `json:"answers,omitempty"`
}

// answers are what install asks the owner of the PC.
type answers struct {
	Catalogs       []string `json:"catalogs"`
	SteamLibraries []string `json:"steam_libraries,omitempty"`
	MaxSessions    int      `json:"max_sessions"`
	UsersDir       string   `json:"users_dir"`
}

// tunnel is what the hub gives an accepted station.
type tunnel struct {
	Name      string
	Site      string
	Address   string `json:"address"`
	Endpoint  string `json:"endpoint"`
	ServerKey string `json:"serverKey"`
	HubTarget string `json:"hubTarget"`
	HubCA     string `json:"hubCa"`
	Image     string `json:"image"`
}

// endpointPattern is a host:port with nothing a wg-quick line could carry further.
var endpointPattern = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}:\d{1,5}$`)

// check refuses a tunnel the station could not use. What the hub sends goes into the wg-quick
// configuration root runs, so a field must never carry a line of its own (PostUp would run
// as root): the VPS must not get the friend's PC.
func (t tunnel) check() error {
	if err := trust.CheckWireGuardKey(t.ServerKey); err != nil {
		return fmt.Errorf("the VPS's key: %w", err)
	}

	if !endpointPattern.MatchString(t.Endpoint) {
		return errors.New("the VPS's endpoint is not a host:port")
	}

	if _, err := netip.ParseAddr(t.Address); err != nil {
		return fmt.Errorf("the tunnel address: %w", err)
	}

	if _, err := netip.ParseAddrPort(t.HubTarget); err != nil {
		return fmt.Errorf("the hub address: %w", err)
	}

	return trust.CheckPinned(t.Image)
}

// enroll spends the code, or picks up a wait an earlier run left, and waits until the owner
// accepts the station.
func (h *Host) enroll(ctx context.Context, code, site, name string, given *answers) (tunnel, error) {
	e, err := h.readEnrollment()

	switch {
	case err == nil:
		h.say("this PC already asked to be let in as %q: waiting for the owner again", e.Name)
	case !errors.Is(err, os.ErrNotExist):
		return tunnel{}, err
	case code == "":
		return tunnel{}, errors.New("-code: the install code from your account page")
	default:
		if e, err = h.spendCode(ctx, code, site, name, given); err != nil {
			return tunnel{}, err
		}
	}

	t, err := h.waitAccepted(ctx, e)
	if err != nil {
		return tunnel{}, err
	}

	t.Name, t.Site = e.Name, e.Site

	return t, t.check()
}

func (h *Host) spendCode(ctx context.Context, code, site, name string, given *answers) (enrollment, error) {
	// The site hands the station the hub's CA, the session image and the tunnel's keys: only
	// over TLS.
	if u, err := url.Parse(site); site == "" || err != nil || u.Scheme != "https" || u.Host == "" {
		return enrollment{}, errors.New("-site: the site's https address, e.g. https://site.example")
	}

	if !trust.StationName.MatchString(name) {
		return enrollment{}, errors.New("-name: lowercase letters, digits and dashes, up to 32")
	}

	if err := h.makeKey(); err != nil {
		return enrollment{}, err
	}

	public, err := h.stationPublicKey()
	if err != nil {
		return enrollment{}, err
	}

	identity, err := h.identityPublicKey()
	if err != nil {
		return enrollment{}, err
	}

	fingerprint, err := h.dtlsFingerprint()
	if err != nil {
		return enrollment{}, err
	}

	raw := make([]byte, 32)
	if _, randErr := rand.Read(raw); randErr != nil {
		return enrollment{}, randErr
	}

	e := enrollment{Site: strings.TrimRight(site, "/"), Name: name, Token: hex.EncodeToString(raw), Answers: given}

	body := map[string]string{
		"code": code, "name": name, "wireguardKey": public, "identityKey": identity,
		"dtlsFingerprint": fingerprint, "token": e.Token,
	}
	if postErr := h.post(ctx, e.Site+"/stations/enroll", body, nil); postErr != nil {
		return enrollment{}, fmt.Errorf("the site did not take the code: %w", postErr)
	}

	data, err := json.Marshal(e)
	if err != nil {
		return enrollment{}, err
	}

	return e, h.writeFile(enrollPath, data, 0o600)
}

// waitAccepted asks the site until the owner accepts or bans the station.
func (h *Host) waitAccepted(ctx context.Context, e enrollment) (tunnel, error) {
	h.say("waiting for the owner to accept %q. You may stop with Ctrl+C: run install again later, without a code, to continue", e.Name)

	for {
		var res struct {
			State  string `json:"state"`
			Tunnel tunnel `json:"tunnel"`
		}

		err := h.post(ctx, e.Site+"/stations/enroll/status", map[string]string{"token": e.Token}, &res)

		switch {
		case err != nil:
			h.say("the site did not answer (%v); asking again", err)
		case res.State == "ENROLL_STATE_ACCEPTED":
			h.say("accepted")
			return res.Tunnel, nil
		case res.State == "ENROLL_STATE_BANNED":
			return tunnel{}, errors.New("the owner did not let this station in")
		}

		select {
		case <-ctx.Done():
			return tunnel{}, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

// post sends body as JSON and reads the answer into out.
func (h *Host) post(ctx context.Context, address string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	res, err := h.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(answer)))
	}

	if out == nil {
		return nil
	}

	return json.Unmarshal(answer, out)
}

func (h *Host) readEnrollment() (enrollment, error) {
	var e enrollment

	data, err := os.ReadFile(h.path(enrollPath))
	if err != nil {
		return e, err
	}

	err = json.Unmarshal(data, &e)

	return e, err
}

// makeKey makes the station's keys: the WireGuard one in keysDir, the identity key and the DTLS
// certificate in stationKeysDir. None of them leaves this PC; a key already there is kept.
func (h *Host) makeKey() error {
	if h.exists(wgKeyPath) && h.exists(identityKeyPath) && h.exists(dtlsCertPath) {
		return nil
	}
	// MkdirAll would give the parents the keys' mode, and the service user reads its
	// configuration from etcDir.
	if err := h.openEtcDir(); err != nil {
		return err
	}

	for _, dir := range []string{keysDir, stationKeysDir} {
		if err := os.MkdirAll(h.path(dir), 0o700); err != nil {
			return err
		}
	}

	if err := h.writeKeyOnce(wgKeyPath, func() (string, error) {
		private, _, err := newKeyPair()
		return private + "\n", err
	}); err != nil {
		return err
	}

	if err := h.writeKeyOnce(identityKeyPath, func() (string, error) {
		private, _, err := newIdentityKey()
		return private + "\n", err
	}); err != nil {
		return err
	}

	return h.writeKeyOnce(dtlsCertPath, wrtc.NewCertificate)
}

// writeKeyOnce writes the secret newKey returns to path unless a key is already there.
func (h *Host) writeKeyOnce(path string, newKey func() (string, error)) error {
	if h.exists(path) {
		return nil
	}

	text, err := newKey()
	if err != nil {
		return err
	}

	return h.writeFile(path, []byte(text), 0o600)
}

// ownStationKeys lets the service user read stationKeysDir, where the keys it uses in sessions
// are: the directory and the keys stay root's, the group gets read access. Owning them, the
// service could plant a link in place of a key that the installer, as root, would write through.
// The service user does not exist yet when makeKey runs during enrollment.
func (h *Host) ownStationKeys() error {
	paths := []string{stationKeysDir, identityKeyPath, dtlsCertPath}
	for _, p := range paths {
		if err := h.run("chown", "root:"+serviceUser, h.path(p)); err != nil {
			return err
		}
	}

	//nolint:gosec // G302: the service user reads the keys through its group
	if err := os.Chmod(h.path(stationKeysDir), 0o750); err != nil {
		return err
	}

	for _, p := range paths[1:] {
		//nolint:gosec // G302: the service user reads the keys through its group
		if err := os.Chmod(h.path(p), 0o640); err != nil {
			return err
		}
	}

	return nil
}
