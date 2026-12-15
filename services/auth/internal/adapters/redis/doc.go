// Package redis keeps what auth holds for a while in Redis: login sessions and their refresh
// tokens, OAuth states, TV logins and the counts of failed logins.
//
// Boundaries: the service reaches it through the ports it declares.
// Invariants: a session is found through its index entries, never by scanning keys; what must
// change together changes in one transaction or one script (refresh rotation, the one-time read of
// an OAuth state, a failed login and its expiry).
// Errors: the storage's errors (internal/storage).
// Concurrency: safe for concurrent use; the pool bounds the connections.
package redis
