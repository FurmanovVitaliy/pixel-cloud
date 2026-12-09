package confkit

import (
	"os"
	"strings"
)

// ResolvePaths resolves paths from environment variables, container paths, and local paths.
func ResolvePaths(envVar string, containerPaths, localPaths []string) []string {
	if env := os.Getenv(envVar); env != "" {
		return strings.Split(env, ":")
	}

	if isContainerEnv() {
		return containerPaths
	}

	return localPaths
}

func isContainerEnv() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}

	if strings.Contains(os.Getenv("HOSTNAME"), "container") {
		return true
	}

	return false
}
