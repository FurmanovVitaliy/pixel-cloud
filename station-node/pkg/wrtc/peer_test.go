package wrtc_test

import (
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPeer_ListensOnlyOnTheGivenPorts(t *testing.T) {
	t.Parallel()

	const portMin, portMax = 46000, 46019

	var (
		mu         sync.Mutex
		candidates []string
	)

	gathered := make(chan struct{})

	peer, err := wrtc.New(wrtc.Config{
		H264Profile:     wrtc.ProfileConstrainedBaseline,
		IncludeLoopback: true,
		PortMin:         portMin,
		PortMax:         portMax,
	}, wrtc.Handlers{
		OnCandidate: func(c wrtc.Candidate) {
			mu.Lock()
			defer mu.Unlock()

			candidates = append(candidates, c.Candidate)
		},
		OnGatheringComplete: func() { close(gathered) },
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	defer peer.Close()

	_, err = peer.Offer()
	require.NoError(t, err)

	select {
	case <-gathered:
	case <-time.After(5 * time.Second):
		t.Fatal("candidates were not gathered")
	}

	mu.Lock()
	defer mu.Unlock()

	require.NotEmpty(t, candidates)

	for _, candidate := range candidates {
		// candidate:<foundation> <component> <protocol> <priority> <address> <port> typ ...
		fields := strings.Fields(candidate)
		require.Greater(t, len(fields), 5, candidate)
		port, err := strconv.Atoi(fields[5])
		require.NoError(t, err, candidate)
		assert.GreaterOrEqual(t, port, portMin, candidate)
		assert.LessOrEqual(t, port, portMax, candidate)
	}
}
