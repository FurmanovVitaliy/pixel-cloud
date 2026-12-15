// Package app assembles the showcase from its configuration and runs its two servers: the
// station's gRPC listener and the visitors' HTTP API.
//
// Boundaries: called by cmd/demo; builds domain/showcase, transport/station and transport/web.
// Invariants: the session's limits are swept every second while the showcase runs.
// Errors: Run returns when ctx is done or a server fails, with the servers' errors.
// Concurrency: Run blocks; New and Run are called once.
package app
