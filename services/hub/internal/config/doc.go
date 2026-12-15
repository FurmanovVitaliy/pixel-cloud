// Package config is the hub's configuration: its structure, defaults, loading and validation.
//
// Boundaries: cmd/hub loads it once; app hands the other packages the parts they need as values.
// Invariants: Load starts from Default, so a key the file leaves out keeps its default and a value
// the file states wins, false, 0 and an empty list included; a key the structure does not know is
// an error, except the retired library and demo sections, which Retired names.
// Errors: Load and Validate report every problem at once; in prod, plain gRPC, a missing services'
// CA or admin listener and development secrets are problems too.
// Concurrency: read-only after Load.
package config
