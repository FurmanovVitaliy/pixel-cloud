// Package accounts is a player's account with a password of its own: registering it (by invite,
// unless anyone may), logging in by email and password, and changing or resetting the password
// with the recovery file the hub checks.
//
// Boundaries: accounts live in Users; Invites spends the invite; Sessions opens the login and
// ends the others; Notices emails what happened (the mailing feature).
// Invariants: the password the server sees is the value the browser derives, kept only as a bcrypt
// hash; a wrong email or password answers alike and as slowly, and counts against the email
// (LoginLimiter) whether or not an account has it. A password changed ends the other sessions; a
// password reset ends them all.
// Errors: ErrEmailAlreadyExists, ErrUsernameAlreadyExists, *TooManyLoginsError, and account's.
// Concurrency: safe for concurrent use.
package accounts
