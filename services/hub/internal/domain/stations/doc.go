// Package stations is the hub's side of the stations: their registry and metadata, the commands
// sent down their streams and the answers awaited, the pick of a station for a play session, and
// the signaling sessions between a player and a station.
//
// Boundaries: the policy calls it; the transport hands it the station's streams as channels and
// writers; adapters/redis keeps the metadata (MetadataService's port).
// Invariants: a station is known by name and by the tunnel address it registered from; a command
// stream that ended is forgotten only if no newer one came; a signaling session has one player at
// a time.
// Errors: the apperror values of errors.go; a command without an answer in time is
// ErrCommandTimeout.
// Concurrency: every service is safe from many goroutines; the registry and the sessions live in
// this process's memory.
package stations
