// Package grpcapi is auth's gRPC transport: the Auth service of the main listener (the gateway and
// the hub) and AuthAdmin of the owner's panel.
//
// Boundaries: a handler reads the gateway's metadata (the login cookies, the client's address and
// user agent), validates the request (protoc-gen-validate), calls a feature through the ports of
// ports.go and turns its errors into the API's (API-0xx). No logic of its own.
// Invariants: every method of Auth has one rule in access (callers.go) — the service that may
// call it and the class of caller it serves; a method without one is refused. A player's or an
// ADMIN's method refuses a caller without the login cookies before it reads the request.
// Errors: the API's own (auth_api.go); an error that is not an AppError reaches the client as
// Internal, and the log keeps what it was (grpcapp).
// Concurrency: the handlers share nothing but the features.
package grpcapi
