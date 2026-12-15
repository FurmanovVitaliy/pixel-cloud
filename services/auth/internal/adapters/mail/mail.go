// Package mail sends auth's emails: over Resend, or into the log on a development run.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
)

// Resend sends over the Resend HTTP API.
type Resend struct {
	apiKey   string
	from     string
	client   *http.Client
	endpoint string
}

// NewResend is a sender over Resend from the address, e.g. "PixelCloud <no-reply@mail.example.com>".
func NewResend(apiKey, from string, client *http.Client) *Resend {
	return &Resend{apiKey: apiKey, from: from, client: client, endpoint: "https://api.resend.com/emails"}
}

// Send sends the email; an answer other than 2xx is an error with its status.
func (r *Resend) Send(ctx context.Context, to string, m mailing.Message) error {
	body, err := json.Marshal(map[string]any{"from": r.from, "to": []string{to}, "subject": m.Subject, "text": m.Text, "html": m.HTML})
	if err != nil { //coverage:ignore a map of strings always marshals
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+r.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("resend: status %d", resp.StatusCode)
	}

	return nil
}

// Log writes the emails to the log instead of sending them: development without a Resend key.
type Log struct {
	log *slog.Logger
}

// NewLog is a sender into the log.
func NewLog(log *slog.Logger) *Log {
	return &Log{log: log}
}

// Send logs the email, its text included.
func (l *Log) Send(ctx context.Context, to string, m mailing.Message) error {
	l.log.InfoContext(ctx, "email not sent: no mail.resend_api_key", "to", to, "subject", m.Subject, "text", m.Text)
	return nil
}
