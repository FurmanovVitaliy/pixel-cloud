// Package admin is what the owner and the site's ADMINs do to other accounts: the owner's panel
// (Service: users, every login session, invites, block, delete) and an ADMIN's block on the site
// (Site).
//
// Boundaries: the panel's listener takes only the owner's certificate, so Service asks for no
// token; Site asks Admins for an ADMIN now. Invites go through the invites feature.
// Invariants: a blocked user's live sessions end, so the hub stops their game at its next check;
// the last ADMIN who can log in is not deleted. Users are logged by id, never by email.
// Errors: ErrLastAdmin, ErrBlockFailed, and account's errors.
// Concurrency: safe for concurrent use.
package admin
