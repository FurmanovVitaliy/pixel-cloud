package config

import "embed"

// Resources holds inputs/controllers/*.json, listeners/listeners.json and seccomp/steam.json,
// the steam mode's seccomp profile.
//
//go:embed inputs/controllers/*.json listeners/listeners.json seccomp/steam.json
var Resources embed.FS
