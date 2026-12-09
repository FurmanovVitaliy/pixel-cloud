package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// limitedPaths are the routes a guesser would hammer: passwords, invite and install codes,
// refresh tokens, password resets and recovery files, and the device route, which checks the
// password for a new recovery file. Each client address gets one
// bucket for all of them.
var limitedPaths = []string{
	"/auth/login", "/auth/register", "/auth/refresh-token", "/auth/oauth", "/stations/",
	"/auth/forgot-password", "/auth/reset-password/", "/play/keys/recovery/", "/play/keys/devices",
	// The TV sign-in. The poll is not here: the TV asks about every two seconds,
	// and a limit of 30 a minute would lock the screen out. These three are exact paths,
	// so they do not catch /auth/tv-login/poll.
	"/auth/tv-login", "/auth/tv-login/claim", "/auth/tv-login/finish",
}

// RateLimit lets each client address make perMinute requests a minute to the limited paths,
// with a burst of as many; more get 429. A station waiting for the owner asks every 10 s.
// It runs after FromProxy, so RemoteAddr is the client's.
func RateLimit(perMinute int) func(http.Handler) http.Handler {
	return limitRequests(perMinute, func(r *http.Request) bool { return r.Method == http.MethodPost && limited(r.URL.Path) })
}

// WriteLimit lets each client address make perMinute writes a minute (any method but GET, HEAD and
// OPTIONS), with a burst of as many; more get 429. Each write reaches a service, and POST /play
// starts a container on a station: a person never makes that many, a script does. The TV polls its
// sign-in every 2 s and a waiting station every 10 s, well within it.
func WriteLimit(perMinute int) func(http.Handler) http.Handler {
	return limitRequests(perMinute, func(r *http.Request) bool {
		return r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	})
}

// limitRequests gives each client address a bucket of perMinute requests a minute for the requests
// counted says, with a burst of as many.
func limitRequests(perMinute int, counted func(*http.Request) bool) func(http.Handler) http.Handler {
	l := &limiter{every: rate.Every(time.Minute / time.Duration(perMinute)), burst: perMinute, clients: map[string]*client{}}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if counted(r) && !l.allow(clientAddress(r), time.Now()) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, `{"code":8,"message":"too many requests, wait a minute"}`, http.StatusTooManyRequests)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func limited(path string) bool {
	for _, p := range limitedPaths {
		if path == p || (strings.HasSuffix(p, "/") && strings.HasPrefix(path, p)) {
			return true
		}
	}

	return false
}

// clientAddress is the client's bucket: its IPv4 address, or its IPv6 /64, which one
// household holds whole.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}

	if addr = addr.Unmap(); addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}

	return addr.String()
}

// maxClients bounds the table: past it the new addresses share the overflow bucket, so one
// who fills the table does not lock the others out.
const maxClients = 100_000

type client struct {
	bucket *rate.Limiter
	seen   time.Time
}

type limiter struct {
	every   rate.Limit
	burst   int
	mu      sync.Mutex
	clients map[string]*client
	swept   time.Time
	// overflow is the bucket of the addresses past maxClients, ten clients' worth.
	overflow *rate.Limiter
}

func (l *limiter) allow(address string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Addresses quiet for 10 minutes have full buckets again: they are forgotten.
	if now.Sub(l.swept) > time.Minute {
		for a, c := range l.clients {
			if now.Sub(c.seen) > 10*time.Minute {
				delete(l.clients, a)
			}
		}

		l.swept = now
	}

	c, ok := l.clients[address]
	if !ok {
		if len(l.clients) >= maxClients {
			if l.overflow == nil {
				l.overflow = rate.NewLimiter(l.every*10, l.burst*10)
			}

			return l.overflow.AllowN(now, 1)
		}

		c = &client{bucket: rate.NewLimiter(l.every, l.burst)}
		l.clients[address] = c
	}

	c.seen = now

	return c.bucket.AllowN(now, 1)
}
