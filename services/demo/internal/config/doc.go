// Package config is the showcase's configuration: its structure, defaults, loading and
// validation.
//
// Boundaries: cmd/demo loads it once; app hands the other packages the parts they need as
// values.
// Invariants: Load starts from Default, so a key the file leaves out keeps its default and a
// value the file states wins; a key the structure does not know is an error.
// Errors: Load and Validate report every problem at once; in prod, a station listener without
// TLS, no site origin and no proxy are problems too.
// Concurrency: read-only after Load.
package config
