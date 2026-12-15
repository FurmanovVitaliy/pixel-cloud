package grpcapi

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A stream the hub ends itself ends with no error; logging it must not bring the hub down.
func TestEndAttrs_TakesNoError(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)

	assert.NotPanics(t, func() { log.Info("stream ended", endAttrs(nil)...) })
	assert.Empty(t, endAttrs(nil))
	assert.Len(t, endAttrs(errors.New("broken")), 1)
}
