// Package redis keeps the hub's stations and game library in its Redis.
//
// Boundaries: domain/station and domain/library read and write through it; it knows only their
// models and the Redis client.
// Invariants: a station's keys are listed in stations:known, so nothing walks the keyspace; a
// game's card goes with its name and Steam app id indexes.
// Errors: the apperror values of each file; a game that is not there is model.ErrGameNotFound.
// Concurrency: safe from many goroutines, as the Redis client is.
package redis
