// Package steamopenid confirms a Steam account through Steam's OpenID 2.0: the
// player signs in on Steam's own page, and Steam tells which account it was. The service
// never sees the player's Steam password.
package steamopenid

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Endpoint is Steam's OpenID provider.
const Endpoint = "https://steamcommunity.com/openid/login"

const openIDNamespace = "http://specs.openid.net/auth/2.0"

// ErrNotConfirmed means Steam did not confirm the answer the browser brought.
var ErrNotConfirmed = errors.New("steam did not confirm the sign-in")

var claimedID = regexp.MustCompile(`^https://steamcommunity\.com/openid/id/(7656\d{13})$`)

// Verifier builds the sign-in address and checks Steam's answer with Steam.
type Verifier struct {
	endpoint string
	client   *http.Client
}

// New creates a Steam OpenID verifier for the endpoint.
func New(endpoint string, timeout time.Duration) *Verifier {
	return &Verifier{endpoint: endpoint, client: &http.Client{Timeout: timeout}}
}

// AuthURL is Steam's sign-in page that sends the browser back to returnTo, within realm.
func (v *Verifier) AuthURL(returnTo, realm string) string {
	q := url.Values{
		"openid.ns":         {openIDNamespace},
		"openid.mode":       {"checkid_setup"},
		"openid.return_to":  {returnTo},
		"openid.realm":      {realm},
		"openid.identity":   {"http://specs.openid.net/auth/2.0/identifier_select"},
		"openid.claimed_id": {"http://specs.openid.net/auth/2.0/identifier_select"},
	}

	return v.endpoint + "?" + q.Encode()
}

// Verify returns the SteamID64 of the answer the browser brought to returnTo. The answer is
// trusted only after Steam itself confirms it (check_authentication): anyone can forge the
// query a browser comes back with.
func (v *Verifier) Verify(ctx context.Context, answer url.Values, returnTo string) (uint64, error) {
	match, err := v.checkAnswer(answer, returnTo)
	if err != nil {
		return 0, err
	}

	if err := v.confirm(ctx, answer); err != nil {
		return 0, err
	}

	return strconv.ParseUint(match[1], 10, 64)
}

// checkAnswer checks the answer before Steam is asked about it, and returns the match of its
// claimed id.
func (v *Verifier) checkAnswer(answer url.Values, returnTo string) ([]string, error) {
	if answer.Get("openid.mode") != "id_res" {
		return nil, fmt.Errorf("%w: mode %q", ErrNotConfirmed, answer.Get("openid.mode"))
	}

	if answer.Get("openid.op_endpoint") != v.endpoint {
		return nil, fmt.Errorf("%w: another provider", ErrNotConfirmed)
	}

	if answer.Get("openid.return_to") != returnTo {
		return nil, fmt.Errorf("%w: another return address", ErrNotConfirmed)
	}

	claimed := answer.Get("openid.claimed_id")

	match := claimedID.FindStringSubmatch(claimed)
	if match == nil || answer.Get("openid.identity") != claimed {
		return nil, fmt.Errorf("%w: not a Steam account", ErrNotConfirmed)
	}
	// The fields Steam signed must include the ones read here.
	signed := map[string]bool{}
	for f := range strings.SplitSeq(answer.Get("openid.signed"), ",") {
		signed[f] = true
	}

	for _, f := range []string{"op_endpoint", "claimed_id", "identity", "return_to", "response_nonce"} {
		if !signed[f] {
			return nil, fmt.Errorf("%w: %s is not signed", ErrNotConfirmed, f)
		}
	}

	return match, nil
}

// confirm asks Steam whether it gave the answer (check_authentication).
func (v *Verifier) confirm(ctx context.Context, answer url.Values) error {
	check := url.Values{}

	for key, values := range answer {
		if strings.HasPrefix(key, "openid.") && len(values) == 1 {
			check.Set(key, values[0])
		}
	}

	check.Set("openid.mode", "check_authentication")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(check.Encode()))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := v.client.Do(req)
	if err != nil {
		return fmt.Errorf("ask steam: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return fmt.Errorf("read steam's answer: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("steam answered %s", resp.Status)
	}

	valid := false

	for line := range strings.SplitSeq(string(body), "\n") {
		if strings.TrimSpace(line) == "is_valid:true" {
			valid = true
		}
	}

	if !valid {
		return ErrNotConfirmed
	}

	return nil
}
