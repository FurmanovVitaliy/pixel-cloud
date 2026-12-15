// Package panel serves pixel-cloud-owner's loopback HTTP web UI for managing stations, users,
// sessions, VPS services, configs, logs, backups, and publishing.
//
// Boundaries: HTTP/htmx handlers and embedded HTML/CSS/JS; talks to hub/auth via hubClient/authClient interfaces and to the VPS via adapters/vps.
// Invariants: binds to 127.0.0.1 only, rejects mismatched Host/Origin, and requires a session cookie from a one-time login token on every route except GET /login.
// Errors: renders user-facing HTML fragments on action failures and records actions in journal.log.
// Concurrency: Server mutex protects tokens, job state, and overview rate baseline; cached admin connections use connCache.
package panel
