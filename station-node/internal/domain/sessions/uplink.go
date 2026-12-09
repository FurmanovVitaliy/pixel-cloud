package sessions

import (
	"slices"
	"sync"
)

// uplink shares the station's own way out between the sessions that stream at once. Each
// player's browser finds the room of its own path, but two of them on one station's Wi-Fi each
// took up to its whole room and both froze in the same seconds (10 + 10-12 Mbit/s
// on a link that takes ~20). A session gets what it asks while the sum fits; past that
// the room is split evenly, and what one does not ask goes to the others.
type uplink struct {
	budget int // kbit/s for all the sessions' video; 0 shares nothing

	mu   sync.Mutex
	asks map[*videoControl]int
}

func newUplink(budget int) *uplink {
	if budget <= 0 {
		return nil
	}

	return &uplink{budget: budget, asks: map[*videoControl]int{}}
}

// share records what v asks and returns what it may have, with the shares of the other
// sessions that are now over theirs.
func (u *uplink) share(v *videoControl, asked int) (int, map[*videoControl]int) {
	if u == nil {
		return asked, nil
	}

	u.mu.Lock()
	defer u.mu.Unlock()

	u.asks[v] = asked
	shares := u.split()

	return shares[v], shares
}

// leave takes v out: a session whose player left sends nothing and needs no share.
func (u *uplink) leave(v *videoControl) {
	if u == nil {
		return
	}

	u.mu.Lock()
	delete(u.asks, v)
	u.mu.Unlock()
}

// split fills the budget from the smallest ask up: each gets its ask or an even part of what
// is left, whichever is less.
func (u *uplink) split() map[*videoControl]int {
	order := make([]*videoControl, 0, len(u.asks))
	for v := range u.asks {
		order = append(order, v)
	}

	slices.SortFunc(order, func(a, b *videoControl) int { return u.asks[a] - u.asks[b] })

	shares := make(map[*videoControl]int, len(order))
	// One session alone finds its path's room itself: the budget is for sharing.
	if len(order) == 1 {
		shares[order[0]] = u.asks[order[0]]
		return shares
	}

	left := u.budget

	for i, v := range order {
		give := min(u.asks[v], left/(len(order)-i))
		shares[v] = give
		left -= give
	}

	return shares
}
