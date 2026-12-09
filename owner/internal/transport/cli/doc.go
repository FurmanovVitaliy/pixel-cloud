// Package cli implements the command-line subcommands of pixel-cloud-owner.
//
// Boundaries: parses subcommand flags and delegates to adapters (ownerdir, vps, systemd) and transport/panel opener.
// Invariants: unknown subcommands report Dispatch(found=false) and valid names via CommandNames.
// Errors: returns flag parsing, validation, or adapter execution errors.
// Concurrency: stateless subcommands; each runs synchronously in the caller's process.
package cli
