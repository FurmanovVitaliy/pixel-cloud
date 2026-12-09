package steamprofile

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
)

var errDown = errors.New("down")

// memory is a cache in memory; getErr and setErr fail its calls.
type memory struct {
	values         map[string]string
	ttl            time.Duration
	getErr, setErr error
}

func (m *memory) Get(_ context.Context, key string) (string, error) {
	if m.getErr != nil {
		return "", m.getErr
	}

	v, ok := m.values[key]
	if !ok {
		return "", redisClient.Nil
	}

	return v, nil
}

func (m *memory) Set(_ context.Context, key string, value any, ttl time.Duration) error {
	if m.setErr != nil {
		return m.setErr
	}

	m.values[key], _ = value.(string)
	m.ttl = ttl

	return nil
}

// api counts its questions; err fails them.
type api struct {
	asked int
	err   error
}

func (a *api) Avatar(context.Context, uint64) (string, error) {
	a.asked++
	return "https://avatars.example/a.jpg", a.err
}

// Steam is asked once in ttl; an account without an avatar is kept as such too.
func TestCached(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := &memory{values: map[string]string{}}
	steam := &api{}
	c := NewCached(steam, cache, time.Hour)

	for range 2 {
		avatar, err := c.Avatar(ctx, 1)
		require.NoError(t, err)
		assert.Equal(t, "https://avatars.example/a.jpg", avatar)
	}

	assert.Equal(t, 1, steam.asked)
	assert.Equal(t, time.Hour, cache.ttl)
	assert.Contains(t, cache.values, "steam:avatar:1")

	cache.values["steam:avatar:2"] = ""
	avatar, err := c.Avatar(ctx, 2)
	require.NoError(t, err)
	assert.Empty(t, avatar)
	assert.Equal(t, 1, steam.asked, "no avatar is an answer too")
}

func TestCached_Failures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	cache := &memory{values: map[string]string{}, getErr: errDown}
	_, err := NewCached(&api{}, cache, time.Hour).Avatar(ctx, 1)
	require.ErrorIs(t, err, errDown)

	_, err = NewCached(&api{err: errDown}, &memory{values: map[string]string{}}, time.Hour).Avatar(ctx, 1)
	require.ErrorIs(t, err, errDown)

	avatar, err := NewCached(&api{}, &memory{values: map[string]string{}, setErr: errDown}, time.Hour).Avatar(ctx, 1)
	require.ErrorIs(t, err, errDown)
	assert.Equal(t, "https://avatars.example/a.jpg", avatar, "the avatar is still given")
}
