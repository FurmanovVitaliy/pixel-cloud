// Package mailing is what auth emails: the codes that confirm a new account's email and reset a
// forgotten password, and the notices of changes to an account (password changed or reset, a
// new recovery file, a new device with the keys to the saves).
//
// Boundaries: the codes live in Codes, the emails go out through Sender (adapters/mail); the
// caller is told by Access, sessions end through Sessions.
// Invariants: a code is kept only as a bcrypt hash, works 15 minutes and 5 tries (spent before
// the comparison), and only the newest one works; no more than 5 confirmation codes and 3 reset
// codes an hour. A reset answers the same whether or not the account exists, and its code is
// made in the background so the time tells nothing either. Only accounts with a password of
// their own get codes and notices.
// Errors: errors.go; a notice that fails is only logged.
// Concurrency: safe for concurrent use; one reset request of a user at a time.
package mailing
