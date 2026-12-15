// Package invites is the one-time invites accounts are created with: an ADMIN makes them on the
// site, the owner on the panel, and a new player uses one to register.
//
// Boundaries: the invites live in Store; an ADMIN of the site is told by Admins.
// Invariants: a code has 128 random bits, is shown once and kept only as its SHA-256; it works
// for TTL and once — the account is created and the invite spent in one statement. Expired
// invites are swept with every new one and at the start.
// Errors: ErrInvalidInvite for a code that does not work or an invite already used.
// Concurrency: safe for concurrent use.
package invites
