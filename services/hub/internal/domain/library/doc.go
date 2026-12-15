// Package library is the hub's game library: the games' cards and which connected stations have
// each game.
//
// Boundaries: the policy fills it from the stations' reports and reads it for the players; the
// cards live in Redis behind its port (adapters/redis), the links to stations in memory.
// Invariants: a game is in the library while a station has it; a game's id is stable for its
// catalog name (circle mode) or Steam app id (steam mode), in this process and the next.
// Errors: ErrGameNotFound for a game no station has; the rest wrap the storage's.
// Concurrency: safe from many goroutines.
package library
