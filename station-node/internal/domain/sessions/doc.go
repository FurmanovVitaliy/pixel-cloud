// Package sessions runs players' play sessions on a station, one container per session: it takes
// a slot and the session's resources, restores the player's data, starts the game, streams it,
// waits for a player who left, and stops the session, giving everything back.
package sessions
