package redis

import (
	"context"
	"fmt"
	"strconv"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
)

// Limit counts the calls of each caller in a window in Redis, so every copy of the hub sees the
// same count: a caller is refused past Max calls until its window ends.
type Limit struct {
	client redisClient.RedisClient
	name   string
	max    int
	window time.Duration
}

// NewLimit is the limit name of max calls a window; its keys are limit:<name>:<caller>.
func NewLimit(client redisClient.RedisClient, name string, maxCalls int, window time.Duration) *Limit {
	return &Limit{client: client, name: name, max: maxCalls, window: window}
}

// countScript counts a call and starts the window with the first one, in one step: a count never
// stays without its expiry. It returns how long the caller waits yet, in milliseconds; 0 lets
// the call in.
const countScript = `
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[2]) end
if n > tonumber(ARGV[1]) then
  local ttl = redis.call('PTTL', KEYS[1])
  if ttl < 0 then redis.call('PEXPIRE', KEYS[1], ARGV[2]); ttl = tonumber(ARGV[2]) end
  return ttl
end
return 0`

// Allow counts a call of the caller and tells how long it must wait before the next one: zero
// lets this call in.
func (l *Limit) Allow(ctx context.Context, caller string) (time.Duration, error) {
	res, err := l.client.Eval(ctx, countScript, []string{"limit:" + l.name + ":" + caller},
		strconv.Itoa(l.max), strconv.FormatInt(l.window.Milliseconds(), 10))
	if err != nil {
		return 0, fmt.Errorf("limit %s: %w", l.name, err)
	}

	ms, ok := res.(int64)
	if !ok { //coverage:ignore the script answers an integer
		return 0, fmt.Errorf("limit %s: unexpected answer %v", l.name, res)
	}

	return time.Duration(ms) * time.Millisecond, nil
}
