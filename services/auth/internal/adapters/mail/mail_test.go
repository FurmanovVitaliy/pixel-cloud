package mail

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
)

func TestResendSends(t *testing.T) {
	t.Parallel()

	var got map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/emails", r.URL.Path)
		assert.Equal(t, "Bearer k", r.Header.Get("Authorization"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	sender := NewResend("k", "PixelCloud <no-reply@mail.example.com>", server.Client())
	sender.endpoint = server.URL + "/emails"

	require.NoError(t, sender.Send(context.Background(), "alice@example.com", mailing.Message{Subject: "Hi", Text: "Body", HTML: "<p>Body</p>"}))
	assert.Equal(t, "PixelCloud <no-reply@mail.example.com>", got["from"])
	assert.Equal(t, []any{"alice@example.com"}, got["to"])
	assert.Equal(t, "Hi", got["subject"])
	assert.Equal(t, "Body", got["text"])
	assert.Equal(t, "<p>Body</p>", got["html"])
}

func TestResendFails(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	sender := NewResend("k", "from", server.Client())
	sender.endpoint = server.URL + "/emails"

	err := sender.Send(context.Background(), "alice@example.com", mailing.Message{Subject: "Hi", Text: "Body", HTML: "<p>Body</p>"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

// Without a key the email goes to the log, its text with it: a development run reads the code
// there.
func TestLogSends(t *testing.T) {
	t.Parallel()

	var b strings.Builder

	sender := NewLog(slog.New(slog.NewTextHandler(&b, nil)))
	require.NoError(t, sender.Send(context.Background(), "alice@example.com", mailing.Message{Subject: "Code", Text: "123456"}))
	assert.Contains(t, b.String(), "123456")
}

// Resend that nobody answers for, or an address that is no address, is an error.
func TestResendCannotSend(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.NotFoundHandler())
	sender := NewResend("k", "from", server.Client())
	sender.endpoint = server.URL
	server.Close()

	require.Error(t, sender.Send(context.Background(), "a@example.com", mailing.Message{}))

	sender.endpoint = "http://bad\x7fhost"
	require.Error(t, sender.Send(context.Background(), "a@example.com", mailing.Message{}))
}
