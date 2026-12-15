// Package showcase is the guest showcase: one station, one game slot, and visitors without an
// account who play on it for a few minutes.
//
// Boundaries: called by transport/web for the visitors and by transport/station for the
// station; it talks to the station only through the Station port. It knows nothing of HTTP,
// WebSocket or gRPC.
// Invariants: at most one session at a time; a session lives no longer than the session
// limit and no longer than the disconnect limit without its visitor; only the holder of the
// session's token connects to it or ends it; the service keeps no copy of the token, only
// its hash.
// Errors: the refusals of errors.go; a station's failure ends the session.
// Concurrency: Service is safe for concurrent use; commands to the station run outside its
// lock.
package showcase
