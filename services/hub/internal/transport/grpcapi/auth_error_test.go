package grpcapi

import (
	"errors"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A failed check of the login tells the player what to do, by its own code: log in, confirm the
// email, or try again; any other error is not the login's.
func TestAuthError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		err  error
		want error
		code codes.Code
	}{
		{play.ErrUnauthenticated, ErrLoginRequired, codes.Unauthenticated},
		{play.ErrForbidden, ErrNotAllowed, codes.PermissionDenied},
		{play.ErrAuthUnavailable, ErrLoginUnchecked, codes.Unavailable},
	} {
		got := authError(tc.err)
		require.ErrorIs(t, got, tc.want)
		assert.Equal(t, tc.code, status.Code(got))
	}

	assert.NoError(t, authError(errors.New("a storage failed")))
}
