package steamproxy

import "path/filepath"

// Driver is the steam mode's input driver: a CUSE uinput per session, its event nodes published
// by udev into a directory of the session.
type Driver struct{}

// Ready reports whether this PC can isolate a session's uinput.
func (Driver) Ready() error { return HostReady() }

// DirReady reports whether published event nodes can be opened.
func (Driver) DirReady() error { return DirReady() }

// ValidID reports whether the session id names a node and a directory.
func (Driver) ValidID(sessionID string) bool { return ValidID(sessionID) }

// Dir is the directory udev publishes the session's event nodes into.
func (Driver) Dir(sessionID string) string { return filepath.Join(InputRoot, sessionID) }

// Start runs the session's uinput proxy.
func (Driver) Start(sessionID string) (string, func(), error) { return Start(sessionID) }
