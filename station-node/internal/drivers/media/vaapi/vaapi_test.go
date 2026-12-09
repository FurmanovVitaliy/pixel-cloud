package vaapi

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// A render node that is not there, or has no primary node, is no GPU to encode on.
func TestProbe_RefusesARenderNodeThatIsNotAGPU(t *testing.T) {
	t.Parallel()

	require.Error(t, Probe(filepath.Join(t.TempDir(), "renderD128")))
	require.ErrorContains(t, Probe(t.TempDir()), "no primary node")
}
