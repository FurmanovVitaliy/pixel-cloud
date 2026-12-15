// Package auth asks the auth service who a player is, whether their login still holds, and about
// an account for the player's recovery file.
//
// Boundaries: the policy and the player keys' API call it; it calls auth over gRPC.
// Invariants: every call is bounded by WithTimeout's timeout.
// Errors: auth's codes become the policy's errors (ErrUnauthenticated, ErrForbidden,
// ErrAuthUnavailable); the rest are wrapped.
// Concurrency: safe from many goroutines.
package auth
