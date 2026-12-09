// Package play orchestrates player play sessions, WebRTC signaling routing, Steam ownership
// checks, save upload grants, and admin session views.
//
// Boundaries: called by transport/grpcapi and app; talks to domain/library, domain/stations,
// domain/saves, and domain/stats, plus external auth, Steam, locking, rate limiting, and
// session routing through its ports. Knows nothing of gRPC or Redis directly.
// Invariants: a player has at most one active play session; a station only exchanges saves for
// a player it hosts or holds an unexpired post-session grant for; a forgotten player cannot
// start a session or have saves uploaded.
// Errors: returns apperror values from errors.go for client-facing refusals and wraps storage
// or station command failures.
// Concurrency: Service methods are safe for concurrent use; per-player and per-session locks
// serialize session creation and signaling phase changes across hub instances.
package play
