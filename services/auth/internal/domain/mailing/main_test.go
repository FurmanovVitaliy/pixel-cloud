package mailing

import (
	"testing"

	"go.uber.org/goleak"
)

// An email sent in the background ends with its send: no test leaves one running.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
