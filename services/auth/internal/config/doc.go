// Package config is auth's configuration: its structure, defaults, loading and validation.
//
// Boundaries: the commands (auth, migrator, invite) load it once; the other packages get the parts
// they need as values.
// Invariants: Load starts from Default, so a key the file leaves out keeps its default and a value
// the file states wins, false and 0 included; a key the structure does not know is an error.
// Errors: Load and Validate report every problem at once; in prod, an open registration, a missing
// caller CA, the administrator's database role and development secrets are problems too.
// Concurrency: read-only after Load.
package config
