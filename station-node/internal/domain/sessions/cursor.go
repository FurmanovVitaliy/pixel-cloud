package sessions

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"
)

// gamescope leaves the game's cursor out of the picture it gives PipeWire: the text helper
// tells where the cursor is and whether the game shows it, and the player's page draws its own
// cursor there. The station passes it on the pad channel, unordered and never sent again:
// only the last place matters, and the helper sends the same one again each second.

// cursorGap is the least time between two cursors to the page, a frame: a container that floods
// the socket gives the player's channel no more than the honest helper.
const cursorGap = 16 * time.Millisecond

// maxScreenSide bounds the game's screen the helper reports: the container is not trusted.
const maxScreenSide = 16384

// cursorMessage is the game's cursor as the page reads it: X, Y on a screen of W × H.
type cursorMessage struct {
	Type  string `json:"type"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Shown bool   `json:"shown"`
}

// parseCursorLine reads the helper's "c <x> <y> <width> <height> <1|0>"; false for anything else.
func parseCursorLine(line string) ([]byte, bool) {
	fields := strings.Fields(line)
	if len(fields) != 6 || fields[0] != "c" {
		return nil, false
	}

	var n [5]int

	for i, f := range fields[1:] {
		v, err := strconv.Atoi(f)
		if err != nil {
			return nil, false
		}

		n[i] = v
	}

	x, y, w, h, shown := n[0], n[1], n[2], n[3], n[4]
	if !onScreen(x, w) || !onScreen(y, h) || (shown != 0 && shown != 1) {
		return nil, false
	}

	data, err := json.Marshal(cursorMessage{Type: "cursor", X: x, Y: y, W: w, H: h, Shown: shown == 1})

	return data, err == nil
}

// onScreen tells a place v on a side of the screen that may be the game's.
func onScreen(v, side int) bool {
	return side > 0 && side <= maxScreenSide && v >= 0 && v < side
}

// cursorRelay passes the helper's cursor to the page of the stream that has its pad channel open.
// A nil relay passes nothing.
type cursorRelay struct {
	mu   sync.Mutex
	send func([]byte) error
	last []byte
	// sentAt is when the page was last sent a cursor; held is set while a later one waits its turn.
	sentAt time.Time
	held   bool
}

// line takes one line of the helper; a cursor within cursorGap of the last one sent waits, and only
// the newest of those goes.
func (r *cursorRelay) line(line string) {
	msg, ok := parseCursorLine(line)
	if r == nil || !ok {
		return
	}

	r.mu.Lock()
	r.last = msg

	if r.held {
		r.mu.Unlock()
		return
	}

	if wait := cursorGap - time.Since(r.sentAt); wait > 0 {
		r.held = true
		r.mu.Unlock()
		time.AfterFunc(wait, r.flush)

		return
	}

	r.mu.Unlock()
	r.flush()
}

// flush sends the newest cursor.
func (r *cursorRelay) flush() {
	r.mu.Lock()
	r.held = false
	r.sentAt = time.Now()
	msg, send := r.last, r.send
	r.mu.Unlock()

	if send != nil && msg != nil {
		_ = send(msg)
	}
}

// open sends to a new stream's page from now on, the last cursor first; nil sends nowhere.
func (r *cursorRelay) open(send func([]byte) error) {
	if r == nil {
		return
	}

	r.mu.Lock()
	r.send = send
	last := r.last
	r.mu.Unlock()

	if send != nil && last != nil {
		_ = send(last)
	}
}
