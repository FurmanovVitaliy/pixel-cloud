// Package grpcapi is the hub's gRPC transport: StationNodeHub for the stations, GatewayHub,
// GameLibrary and StationEnrollment for the gateway, HubAdmin for the owner's panel. It turns
// proto into the domain's types and back, checks who calls, and turns the domain's errors into
// gRPC codes.
//
// Boundaries: app registers its APIs on the listeners; it calls the policy and the features.
// Invariants: a station acts only under the name it registered with, from the address it
// registered from; a player method checks the login before it reads the request; a station's
// data is bounded here (limits.go) before the domain sees it.
// Errors: the apperror values of errors.go, with their gRPC codes; clients tell the refusals of a
// play apart by their codes (API-018, API-021…API-024).
// Concurrency: every handler runs on its own goroutine; a station's and a player's stream run two
// goroutines each, which end with the stream.
package grpcapi
