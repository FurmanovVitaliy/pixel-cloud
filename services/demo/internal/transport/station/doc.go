// Package station is the showcase's side of the station protocol (hub.StationNodeHub): to
// station-node the showcase is its hub. It runs the showcase's commands on the station,
// passes the station's games and ended sessions on, and routes the signaling of the one
// session between the station and the visitor's connection.
//
// Boundaries: called by station-node over gRPC and by transport/web for the signaling; calls
// domain/showcase. The players' data the station sends is read and thrown away, and the
// station never gets any back: a visitor has none.
// Invariants: one station at a time, the one that connected last; a command waits for the
// station's answer no longer than its timeout.
// Errors: a stream that ends takes the station out of the showcase.
// Concurrency: Server is safe for concurrent use.
package station
