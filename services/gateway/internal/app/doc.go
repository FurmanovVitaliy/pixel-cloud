// Package app assembles the gateway from its configuration and runs it.
//
// Boundaries: main calls New and Run; app wires the connections to the services (adapters/backends)
// into the HTTP API (transport/httpapi). It holds no logic of its own.
// Invariants: New starts nothing and touches no network; Run returns after the server stopped and
// the connections closed.
// Errors: New fails on a bad configuration; Run on a server that could not listen or stop in time.
// Concurrency: Run blocks until its context is done.
package app
