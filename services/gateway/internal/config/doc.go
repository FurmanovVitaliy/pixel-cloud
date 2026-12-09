// Package config is the gateway's configuration: its structure, defaults, loading and validation.
//
// Boundaries: main loads it once; the other packages get the parts they need as values.
// Invariants: Load starts from Default, so a key the file leaves out keeps its default and a value
// the file states wins, false and 0 included; a key the structure does not know is an error.
// Errors: Load and Validate report every problem at once; in prod, insecure connections to the
// services and CORS debug are problems too.
// Concurrency: read-only after Load.
package config
