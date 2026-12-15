package scenarios_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingApps counts how often the database is asked for an app.
type countingApps struct {
	fakeApps
	reads atomic.Int32
}

func (c *countingApps) App(ctx context.Context, id int32) (account.App, error) {
	c.reads.Add(1)
	return c.fakeApps.App(ctx, id)
}

// Every player's call names the app; the database is asked for it once.
func TestApps_ReadOnce(t *testing.T) {
	t.Parallel()

	_, users, sessions := newService(t)
	apps := &countingApps{}
	svc := New(slog.New(slog.DiscardHandler), users, apps, map[int32]string{testApp.ID: appSecret}, sessions, time.Minute, time.Hour)

	for range 3 {
		_, _, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "", "")
		require.NoError(t, err)
	}

	assert.Equal(t, int32(1), apps.reads.Load())

	_, _, err := svc.Login(context.Background(), "alice@example.com", "right-password", 99, "", "")
	require.Error(t, err, "an app without a secret is unknown, and not asked for")
	assert.Equal(t, int32(1), apps.reads.Load())
}
