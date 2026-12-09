package wrtc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGuessCandidates_FollowTheOutsidePort(t *testing.T) {
	t.Parallel()

	srflx := webrtc.ICECandidate{
		Foundation: "123", Priority: 1000, Address: "203.0.113.22", Port: 17415,
		Protocol: webrtc.ICEProtocolUDP, Typ: webrtc.ICECandidateTypeSrflx, Component: 1,
		RelatedAddress: "10.0.0.15", RelatedPort: 47003,
	}

	assert.Equal(t, []string{
		"candidate:guess1123 1 udp 999 203.0.113.22 17416 typ srflx raddr 10.0.0.15 rport 47003",
		"candidate:guess2123 1 udp 998 203.0.113.22 17417 typ srflx raddr 10.0.0.15 rport 47003",
	}, guessCandidates(srflx, 2))
}

func TestGuessCandidates_StopAtTheLastPort(t *testing.T) {
	t.Parallel()

	srflx := webrtc.ICECandidate{
		Foundation: "1", Priority: 1000, Address: "203.0.113.22", Port: 65534,
		Protocol: webrtc.ICEProtocolUDP, Typ: webrtc.ICECandidateTypeSrflx, Component: 1,
	}

	assert.Len(t, guessCandidates(srflx, 5), 1)
}

func TestGuessCandidates_OnlyForServerReflexive(t *testing.T) {
	t.Parallel()

	host := webrtc.ICECandidate{
		Foundation: "1", Priority: 1000, Address: "10.0.0.15", Port: 47003,
		Protocol: webrtc.ICEProtocolUDP, Typ: webrtc.ICECandidateTypeHost, Component: 1,
	}

	assert.Empty(t, guessCandidates(host, 5))
}

func TestOutsideCandidate_OnlyTheBrowsersOwnOutsideAddresses(t *testing.T) {
	t.Parallel()

	assert.True(t, outsideCandidate("candidate:842 1 udp 1686052607 198.51.100.18 35216 typ srflx raddr 10.0.0.20 rport 54000"))
	assert.True(t, outsideCandidate("candidate:99 1 udp 41885439 203.0.113.2 49210 typ relay raddr 198.51.100.18 rport 35217"))
	assert.False(t, outsideCandidate("candidate:guess1842 1 udp 1686052606 198.51.100.18 35218 typ srflx"))
	assert.False(t, outsideCandidate("candidate:1 1 udp 2122260223 10.0.0.20 54000 typ host"))
}

func TestPhysicalInterfaces_OnlyThoseWithADevice(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range []string{"wlan0", "docker0", "pixelcloud"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o755))
	}

	require.NoError(t, os.MkdirAll(filepath.Join(dir, "wlan0", "device"), 0o755))

	assert.Equal(t, map[string]bool{"wlan0": true}, physicalInterfaces(dir))
}

func TestPhysicalInterfaces_NoneMeansNoFilter(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "docker0"), 0o755))

	assert.Nil(t, physicalInterfaces(dir))
}
