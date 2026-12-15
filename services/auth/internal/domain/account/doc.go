// Package account is what auth's features share: the user, the session and the app as the
// storages hand them over, the errors of those storages, and how passwords and emails are kept.
//
// Boundaries: features and adapters import it; it imports neither. A type only one feature reads
// lives in that feature.
// Invariants: a password, and a code sent by email, is kept only as a bcrypt hash; an email is
// stored and looked up in its normalized form.
// Errors: the storages' errors (store_errors.go) are what the adapters return and the features
// compare with errors.Is.
// Concurrency: plain values and pure functions.
package account
