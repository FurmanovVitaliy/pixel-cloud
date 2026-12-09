package scenarios_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLimit refuses an email after limit failures, as the Redis one does.
type fakeLimit struct {
	limit    int
	failures map[string]int
}

func (f *fakeLimit) Wait(_ context.Context, email string) (time.Duration, error) {
	if f.failures[email] >= f.limit {
		return time.Minute, nil
	}

	return 0, nil
}

func (f *fakeLimit) Failed(_ context.Context, email string) error {
	f.failures[email]++
	return nil
}

func (f *fakeLimit) Reset(_ context.Context, email string) error {
	delete(f.failures, email)
	return nil
}

// Failures count for every email, an account's or not, and the right password forgets them; past
// the limit even the right password is refused until the wait ends.
func TestLogin_LimitOfFailures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, _ := newService(t)
	limit := &fakeLimit{limit: 3, failures: map[string]int{}}
	svc.WithLoginLimit(limit)

	_, _, err := svc.Login(ctx, "nobody@example.com", "password1", 1, "", "")
	require.ErrorIs(t, err, ErrUserNotFound)
	assert.Equal(t, 1, limit.failures["nobody@example.com"], "an email of no account counts too")

	_, _, err = svc.Login(ctx, "alice@example.com", "wrong-password", 1, "", "")
	require.Error(t, err)
	_, _, err = svc.Login(ctx, "alice@example.com", "right-password", 1, "", "")
	require.NoError(t, err)
	assert.Zero(t, limit.failures["alice@example.com"], "the right password forgets the failures")

	for range 3 {
		_, _, _ = svc.Login(ctx, "Alice@Example.com", "wrong-password", 1, "", "")
	}

	_, _, err = svc.Login(ctx, "alice@example.com", "right-password", 1, "", "")

	var tooMany *TooManyLoginsError
	require.ErrorAs(t, err, &tooMany)
	assert.Equal(t, time.Minute, tooMany.RetryAfter)
}
