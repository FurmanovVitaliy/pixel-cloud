package saves_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/stretchr/testify/assert"
)

type failingGrantsStore struct{ err error }

func (f failingGrantsStore) Grant(context.Context, string, string, time.Duration) (time.Time, error) {
	return time.Time{}, f.err
}
func (f failingGrantsStore) Undo(context.Context, string, string, time.Time) error { return f.err }
func (f failingGrantsStore) Revoke(context.Context, string) error                  { return f.err }
func (f failingGrantsStore) Forget(context.Context, string) error                  { return f.err }
func (f failingGrantsStore) Forgotten(context.Context, string) (bool, error)       { return false, f.err }

func (f failingGrantsStore) Granted(context.Context, string, string) (bool, error) {
	return false, f.err
}

func TestGrants_MemoryStoreAndFallbacks(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := saves.NewGrantsWithStore(nil)

	assert.False(t, g.Granted(ctx, "user_1", "s1"))
	assert.False(t, g.Forgotten(ctx, "user_1"))

	// Expired grant is cleaned up on next Grant
	before := g.Grant(ctx, "user_2", "s_old", -time.Millisecond)
	assert.True(t, before.IsZero())
	assert.False(t, g.Granted(ctx, "user_2", "s_old"))

	// Valid grant & Undo restoring a future before even after Revoke cleared the user map
	g.Grant(ctx, "user_1", "s1", time.Minute)
	assert.True(t, g.Granted(ctx, "user_1", "s1"))

	prev := g.Grant(ctx, "user_1", "s1", 2*time.Minute)
	assert.False(t, prev.IsZero())

	g.Revoke(ctx, "user_1")
	assert.False(t, g.Granted(ctx, "user_1", "s1"))

	g.Undo(ctx, "user_1", "s1", prev)
	assert.True(t, g.Granted(ctx, "user_1", "s1"))

	// Undo with zero removes the grant and cleans up user map
	g.Undo(ctx, "user_1", "s1", time.Time{})
	assert.False(t, g.Granted(ctx, "user_1", "s1"))

	// Forget marks user forgotten and prevents further grants
	g.Grant(ctx, "user_1", "s1", time.Minute)
	g.Forget(ctx, "user_1")
	assert.True(t, g.Forgotten(ctx, "user_1"))
	assert.False(t, g.Granted(ctx, "user_1", "s1"))
	assert.True(t, g.Grant(ctx, "user_1", "s2", time.Minute).IsZero())

	// Store errors fall back safely to zero/false
	fg := saves.NewGrantsWithStore(failingGrantsStore{err: errors.New("redis down")})
	assert.True(t, fg.Grant(ctx, "user_1", "s1", time.Minute).IsZero())
	assert.False(t, fg.Forgotten(ctx, "user_1"))
	assert.False(t, fg.Granted(ctx, "user_1", "s1"))
	fg.Undo(ctx, "user_1", "s1", time.Time{})
	fg.Revoke(ctx, "user_1")
	fg.Forget(ctx, "user_1")
}
