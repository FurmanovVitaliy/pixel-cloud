package wrtc_test

import (
	"log/slog"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fingerprint the owner signs survives a reload of the certificate and is the one the offer
// announces, so the browser can match the two.
func TestCertificate_FingerprintIsInTheOffer(t *testing.T) {
	t.Parallel()

	text, err := wrtc.NewCertificate()
	require.NoError(t, err)

	cert, err := wrtc.LoadCertificate(text)
	require.NoError(t, err)

	print1, err := wrtc.Fingerprint(cert)
	require.NoError(t, err)
	assert.Regexp(t, `^sha-256 ([0-9A-F]{2}:){31}[0-9A-F]{2}$`, print1)

	again, err := wrtc.LoadCertificate(text)
	require.NoError(t, err)

	print2, err := wrtc.Fingerprint(again)
	require.NoError(t, err)
	assert.Equal(t, print1, print2, "the fingerprint is stable across loads")

	peer, err := wrtc.New(wrtc.Config{
		H264Profile:     wrtc.ProfileConstrainedBaseline,
		IncludeLoopback: true,
		Certificate:     again,
	}, wrtc.Handlers{}, slog.Default())
	require.NoError(t, err)

	t.Cleanup(peer.Close)

	offer, err := peer.Offer()
	require.NoError(t, err)
	assert.Contains(t, offer, "a=fingerprint:"+print1, "the offer carries the persistent fingerprint")
}
