package steamopenid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const returnTo = "https://example.com/auth/steam-callback?state=s1"

// steam answers check_authentication with valid, and records what it was asked.
func steam(t *testing.T, valid bool, asked *url.Values) *Verifier {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*asked, _ = url.ParseQuery(string(body))

		if valid {
			_, _ = w.Write([]byte("ns:http://specs.openid.net/auth/2.0\nis_valid:true\n"))
		} else {
			_, _ = w.Write([]byte("ns:http://specs.openid.net/auth/2.0\nis_valid:false\n"))
		}
	}))
	t.Cleanup(server.Close)

	return New(server.URL, time.Second)
}

func answer(endpoint string) url.Values {
	id := "https://steamcommunity.com/openid/id/76561197960287930"

	return url.Values{
		"openid.ns":             {openIDNamespace},
		"openid.mode":           {"id_res"},
		"openid.op_endpoint":    {endpoint},
		"openid.claimed_id":     {id},
		"openid.identity":       {id},
		"openid.return_to":      {returnTo},
		"openid.response_nonce": {"2026-11-17T10:00:00Zabc"},
		"openid.assoc_handle":   {"1234567890"},
		"openid.signed":         {"signed,op_endpoint,claimed_id,identity,return_to,response_nonce,assoc_handle"},
		"openid.sig":            {"c2lnbmF0dXJl"},
	}
}

func TestVerifyTakesWhatSteamConfirms(t *testing.T) {
	t.Parallel()

	var asked url.Values

	v := steam(t, true, &asked)

	id, err := v.Verify(context.Background(), answer(v.endpoint), returnTo)

	require.NoError(t, err)
	assert.Equal(t, uint64(76561197960287930), id)
	assert.Equal(t, "check_authentication", asked.Get("openid.mode"))
	assert.Equal(t, "c2lnbmF0dXJl", asked.Get("openid.sig"))
}

// A forged or altered answer is refused: Steam does not confirm it, it names another account
// form, another return address, another provider, or leaves the fields read here unsigned.
func TestVerifyRefusesWhatSteamDoesNotConfirm(t *testing.T) {
	t.Parallel()

	var asked url.Values

	notValid := steam(t, false, &asked)
	_, err := notValid.Verify(context.Background(), answer(notValid.endpoint), returnTo)
	require.ErrorIs(t, err, ErrNotConfirmed)

	v := steam(t, true, &asked)
	for name, change := range map[string]func(url.Values){
		"another account form": func(a url.Values) {
			a.Set("openid.claimed_id", "https://evil.example/openid/id/76561197960287930")
			a.Set("openid.identity", a.Get("openid.claimed_id"))
		},
		"identity differs":    func(a url.Values) { a.Set("openid.identity", "https://steamcommunity.com/openid/id/76561197960287931") },
		"another return":      func(a url.Values) { a.Set("openid.return_to", "https://example.com/auth/steam-callback?state=other") },
		"another provider":    func(a url.Values) { a.Set("openid.op_endpoint", "https://evil.example/openid") },
		"claimed id unsigned": func(a url.Values) { a.Set("openid.signed", "signed,op_endpoint,identity,return_to,response_nonce") },
		"not an answer":       func(a url.Values) { a.Set("openid.mode", "cancel") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := answer(v.endpoint)
			change(a)
			_, err := v.Verify(context.Background(), a, returnTo)
			assert.ErrorIs(t, err, ErrNotConfirmed)
		})
	}
}

func TestAuthURLAsksSteamToChooseTheAccount(t *testing.T) {
	t.Parallel()

	u, err := url.Parse(New(Endpoint, time.Second).AuthURL(returnTo, "https://example.com"))
	require.NoError(t, err)
	assert.Equal(t, "steamcommunity.com", u.Host)
	assert.Equal(t, "checkid_setup", u.Query().Get("openid.mode"))
	assert.Equal(t, returnTo, u.Query().Get("openid.return_to"))
	assert.Equal(t, "https://example.com", u.Query().Get("openid.realm"))
}

// Steam that cannot be asked, answers with an error status or breaks off its answer confirms
// nothing.
func TestVerifyFailsWhenSteamDoesNotAnswer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	for name, handler := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "busy", http.StatusServiceUnavailable) },
		"cut": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("is_valid:"))
		},
	} {
		server := httptest.NewServer(handler)
		v := New(server.URL, time.Second)

		_, err := v.Verify(ctx, answer(v.endpoint), returnTo)
		require.Error(t, err, name)
		server.Close()
	}

	server := httptest.NewServer(http.NotFoundHandler())
	v := New(server.URL, time.Second)
	server.Close()

	_, err := v.Verify(ctx, answer(v.endpoint), returnTo)
	require.Error(t, err, "nobody listens")

	v = New("http://bad\x7fhost", time.Second)
	_, err = v.Verify(ctx, answer(v.endpoint), returnTo)
	require.Error(t, err, "no address at all")
}
