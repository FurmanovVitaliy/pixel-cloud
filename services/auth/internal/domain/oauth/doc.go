// Package oauth logs a player in through an OAuth provider (GitHub, through goth): Begin keeps the
// provider's session under a new state and gives the provider's page, Callback takes the state
// back, asks the provider who the player is and opens a login session.
//
// Boundaries: states live in States (Redis), accounts in Users; Sessions opens the session.
// Invariants: a state has 256 random bits and works once; an email with a password account is
// not taken over by OAuth (ErrLocalAccountExists); an unknown email gets an account only with
// CreatesUsers. The name a new account gets is the provider's nickname or name, never the email.
// Errors: ErrProviderNotSupported, ErrLocalAccountExists, ErrRegistrationClosed, and
// account.ErrInvalidToken for a state that is unknown, expired or answered already.
// Concurrency: safe for concurrent use.
package oauth
