package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The example configs the repository carries load and pass the service's own validation: an
// example that falls behind the code fails here, not on an operator's machine.
func TestExampleConfigsAreValid(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"../../config/local.example.yaml",
	} {
		_, passed, err := Load(path)
		require.NoError(t, err, path)
		assert.Empty(t, passed, "%s names retired settings", path)
	}
}
