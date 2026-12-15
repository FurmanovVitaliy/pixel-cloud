package mode

import "sync/atomic"

// Mode is the mode.
type Mode string

const (
	// Circle means the games of the station's folders.
	Circle Mode = "circle"
	// Steam means the games of the station's Steam libraries, played through the Steam client
	// under the player's own account.
	Steam Mode = "steam"
)

// Switch is the station's current mode, shared by the parts that act on it. A station that
// has not registered yet is in the circle mode.
type Switch struct {
	current atomic.Value
}

// NewSwitch creates a switch.
func NewSwitch() *Switch {
	s := &Switch{}
	s.current.Store(Circle)

	return s
}

// Get returns the current mode.
func (s *Switch) Get() Mode {
	return s.current.Load().(Mode) //nolint:errcheck,forcetypeassert // current holds only Mode, stored from the start
}

// Set makes mode current and tells whether it was another one.
func (s *Switch) Set(mode Mode) bool {
	return s.current.Swap(mode).(Mode) != mode //nolint:errcheck,forcetypeassert // current holds only Mode, stored from the start
}
