// Package backends connects the gateway to the gRPC services behind it: auth and the hub.
//
// Boundaries: Dial builds client connections from the configuration; the HTTP transport uses them
// for grpc-gateway's proxied routes and its own handlers.
// Invariants: each service has one connection, with TLS when the configuration says secure,
// OpenTelemetry instrumentation and the service's call timeout on every unary call.
// Errors: Dial fails only on a bad configuration (an unreadable certificate, an invalid address);
// an unreachable service shows in the calls and in /readyz.
// Concurrency: the connections are safe for concurrent use; Close once, at the gateway's stop.
package backends
