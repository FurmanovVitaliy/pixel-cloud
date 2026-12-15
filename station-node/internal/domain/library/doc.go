// Package library is the station's library of games: it scans the catalogs (circle mode) or the
// Steam libraries (steam mode), keeps the games in memory with a hash of what it scanned, and
// scans again when they change. The hub gets the library and its hash.
package library
