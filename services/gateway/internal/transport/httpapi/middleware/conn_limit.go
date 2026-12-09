package middleware

import (
	"net/http"
	"sync"
)

// ConnLimit bounds the open connections of a route that holds them, the signaling WebSocket: per
// client address, so one address cannot take the gateway's connections, and in all, so the copy
// stays within its memory. A place is taken before the upgrade, when refusing costs nothing.
type ConnLimit struct {
	perAddress int
	total      int

	mu   sync.Mutex
	open map[string]int
	all  int
}

// NewConnLimit allows perAddress connections from one client address (an IPv4 address or an
// IPv6 /64) and total from all.
func NewConnLimit(perAddress, total int) *ConnLimit {
	return &ConnLimit{perAddress: perAddress, total: total, open: map[string]int{}}
}

// Acquire takes a place for r's client; release gives it back, once. Without a place it returns
// false and the caller refuses the connection.
func (l *ConnLimit) Acquire(r *http.Request) (release func(), ok bool) {
	address := clientAddress(r)

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.all >= l.total || l.open[address] >= l.perAddress {
		return nil, false
	}

	l.all++
	l.open[address]++

	var once sync.Once

	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()

			l.all--
			// An address with nothing open leaves the table: it holds open connections only.
			l.open[address]--
			if l.open[address] == 0 {
				delete(l.open, address)
			}
		})
	}, true
}
