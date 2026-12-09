package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcclient"
)

// closeOnly is resources whose Close says what it was told to.
type closeOnly struct {
	called bool
	err    error
}

func (c *closeOnly) Close(context.Context) error {
	c.called = true
	return c.err
}

// Close gives the resources back and closes the hub's connections, and reports what it could not
// release.
func TestClose(t *testing.T) {
	t.Parallel()

	clients := grpcclient.NewGRPCClientManager(slog.New(slog.DiscardHandler), "", "")
	_, err := clients.GetClient("hub", "127.0.0.1:1", false)
	require.NoError(t, err)

	res := &closeOnly{err: errors.New("orphan")}
	a := &App{resources: res, clients: clients}

	require.ErrorContains(t, a.Close(t.Context()), "orphan")
	assert.True(t, res.called)
	assert.Empty(t, clients.GetClients(), "the hub's connections are closed")
}
