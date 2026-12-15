// Package sessions is auth's login sessions: it opens them with their tokens, exchanges refresh
// tokens, lists and ends them, and tells who a caller is (VerifyAccess, Me, Admin, SessionAlive).
//
// Boundaries: the other features reach it through ports of their own; the storages through Store,
// Users and Apps. token signs and verifies the JWTs.
// Invariants: an access token is checked against its app's secret from the config and against
// its live session of the same user and app; the user's block and role are read from the
// database on every check. A session keeps the hash of its refresh token, the device and the
// country, never the token, the address or the user agent. A refresh token works once: one used
// again ends the session, except within refreshGrace of its replacement.
// Errors: errors.go for the client; the storages' errors are wrapped.
// Concurrency: safe for concurrent use; the app cache is a sync.Map.
package sessions
