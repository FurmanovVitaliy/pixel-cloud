package software_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/media/software"
)

func TestSoftwareDriver(t *testing.T) {
	t.Parallel()

	card, err := software.PrimaryNodeFor("/dev/dri/renderD999")
	require.NoError(t, err)
	assert.Empty(t, card)
	require.NoError(t, software.Probe("/dev/dri/renderD999"))
}
