// Package steam links a player's Steam account through Steam's OpenID, so the player can play
// their own Steam games, and shows the linked account's avatar.
//
// Boundaries: the caller is told by Access; the link's state lives in States, the linked ids in
// Store; Verifier is Steam's OpenID (adapters/steamopenid), Avatars its Web API (adapters/
// steamprofile).
// Invariants: a link's state has 256 random bits and works once, for its player, 5 minutes;
// Steam's answer is checked against the return address with that state. A Steam account is
// linked to one user at most.
// Errors: errors.go.
// Concurrency: safe for concurrent use.
package steam
