// Package dto is the JSON of the signaling WebSocket: the browser's messages with string enums,
// converted to and from the hub's protobuf messages.
//
// Boundaries: httpapi's signaling handler reads and writes these; the hub sees only protobuf.
// Invariants: a client message of an unknown type is an error, never a zero value passed on.
// Errors: ToProto fails on a message the hub could not read.
// Concurrency: plain values.
package dto
