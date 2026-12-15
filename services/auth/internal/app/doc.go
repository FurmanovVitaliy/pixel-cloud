// Package app assembles auth from its configuration and runs it.
//
// Boundaries: main calls New and Run; app wires the storages (Postgres, Redis), the outside
// services (mail, Steam, GeoIP) and the service into the main and the admin gRPC listeners. It
// holds no logic of its own.
// Invariants: New connects to the databases but listens on nothing; Run returns after every
// listener stopped and the connections closed.
// Errors: New fails on a database it cannot reach or a listener it cannot set up; Run on a
// listener that could not listen.
// Concurrency: Run blocks until its context is done.
package app
