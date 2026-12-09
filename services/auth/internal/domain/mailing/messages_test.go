package mailing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// Every email has the same words in text and HTML; the HTML escapes what it is given and loads
// nothing from outside.
func TestTemplates(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 28, 9, 5, 0, 0, time.UTC)
	for _, m := range []Message{
		verifyCodeMessage("123456"), resetCodeMessage("12345678"), passwordChangedMessage(at), passwordResetMessage(at, "with a code from email"),
		recoveryMadeMessage(at), deviceAddedMessage(at, "Firefox on Linux <script>"),
	} {
		assert.NotEmpty(t, m.Subject)
		assert.Contains(t, m.HTML, "<!doctype html>")
		assert.NotContains(t, m.HTML, "http", "nothing from outside: "+m.Subject)
		assert.NotContains(t, m.HTML, "<script>")
		assert.NotEmpty(t, m.Text)
	}

	reset := resetCodeMessage("12345678")
	assert.Contains(t, reset.Subject, "12345678")
	assert.Contains(t, reset.Text, "12345678")
	assert.Contains(t, reset.HTML, "12345678")
	assert.Contains(t, reset.Text, "recovery file", "it says what a reset does not open")
	assert.Contains(t, passwordChangedMessage(at).Text, "28 November 2026, 09:05 UTC")
	assert.Contains(t, deviceAddedMessage(at, "Firefox on Linux <script>").Text, "Firefox on Linux <script>", "the text is as given")
}
