// Package tvlogin signs the TV app in: the TV shows a short code, a phone logged in to the site
// confirms it, and the TV polls with its device code until the tokens of its own session come.
//
// Boundaries: the tickets live in Store (Redis); the phone's caller is told by Access, and the
// TV's session is opened by Sessions.
// Invariants: a user code has 8 characters of an alphabet without look-alikes (40 bits) and works
// 5 minutes; only the account that claimed a code finishes it, and the session it opens belongs
// to the TV (named from the TV's user agent, placed from the TV's address). The poll gives the
// tokens only after Finish, and again on every poll until the ticket expires.
// Errors: ErrNotFound, ErrClaimed, ErrKey.
// Concurrency: safe for concurrent use.
package tvlogin
