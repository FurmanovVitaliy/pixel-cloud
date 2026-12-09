package redis

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// refreshKey holds the hash of a session's current refresh token, refreshPrevKey the one it
// replaced, for a short grace. A session opened before rotation keeps its hash in its record only.
func refreshKey(sessionID string) string { return "server_session_refresh:" + sessionID }

func refreshPrevKey(sessionID string) string { return "server_session_refresh_prev:" + sessionID }

// rotateRefresh replaces the current hash (KEYS[1], or ARGV[5] from the record when there is none
// yet) by ARGV[2] when ARGV[1] is it, keeping ARGV[1] as the previous one (KEYS[2]) for ARGV[4] ms.
// 1: rotated; 2: ARGV[1] is the previous one, within its grace; 0: neither.
const rotateRefresh = `
local current = redis.call('GET', KEYS[1])
if not current then current = ARGV[5] end
if current == ARGV[1] then
  redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
  redis.call('SET', KEYS[2], ARGV[1], 'PX', ARGV[4])
  return 1
end
if redis.call('GET', KEYS[2]) == ARGV[1] then
  return 2
end
return 0`

// RotateRefresh makes nextHash the session's refresh token in place of presentedHash, at once:
// of two exchanges of one token only one rotates. A token replaced less than grace ago answers
// RefreshGrace (a second tab's exchange); any other is RefreshReused.
func (s *Storage) RotateRefresh(ctx context.Context, session account.Session, presentedHash, nextHash string, ttl, grace time.Duration) (account.RefreshRotation, error) {
	if ttl <= 0 {
		return account.RefreshReused, nil
	}

	res, err := s.client.Eval(ctx, rotateRefresh,
		[]string{refreshKey(session.ID), refreshPrevKey(session.ID)},
		presentedHash, nextHash, ttl.Milliseconds(), grace.Milliseconds(), session.RefreshToken)
	if err != nil {
		return 0, apperror.Wrap(err, account.ErrInternal)
	}

	code, _ := res.(int64)

	switch code {
	case 1:
		return account.RefreshRotated, nil
	case 2:
		return account.RefreshGrace, nil
	}

	return account.RefreshReused, nil
}
