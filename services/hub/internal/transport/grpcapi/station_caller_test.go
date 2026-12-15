package grpcapi

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func from(ip string) context.Context {
	return peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP(ip), Port: 40000}})
}

func newCallerAPI(t *testing.T) *hubStationAPI {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	commands := stations.NewCommandService(log, &ids{}, time.Second, 0)
	sig := stations.NewSignalingService(log, time.Hour)

	require.NoError(t, commands.RegisterStation(context.Background(), stations.Station{ID: "station-1", Address: "192.0.2.2"}))

	lifecycle := stations.NewLifecycle(log, "hub-1", nil, commands, sig, nil, &ids{})
	playSvc := play.NewService(log, nil, nil, commands, lifecycle, &sigSessionRouter{}, &ids{}, players{}, nil)

	return &hubStationAPI{stations: lifecycle, play: playSvc}
}

// The streams of a station are refused to a caller at another address.
func TestCheckCaller(t *testing.T) {
	t.Parallel()
	h := newCallerAPI(t)

	require.NoError(t, h.checkCaller(from("192.0.2.2"), "station-1"))
	assert.Equal(t, codes.PermissionDenied, status.Code(h.checkCaller(from("192.0.2.3"), "station-1")))
	assert.Equal(t, codes.NotFound, status.Code(h.checkCaller(from("192.0.2.2"), "station-9")),
		"an unknown station registers again")
}

// The saves RPCs honor x-station-name only from the station's address.
func TestSavesAllowed_RefusesANameFromAnotherAddress(t *testing.T) {
	t.Parallel()
	h := newCallerAPI(t)
	ctx := metadata.NewIncomingContext(from("192.0.2.3"), metadata.Pairs(stationNameKey, "station-1"))

	assert.False(t, h.savesAllowed(ctx, "user_1"))
}

func TestCallerAddress_IsTheIPWithoutThePort(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "192.0.2.2", callerAddress(from("192.0.2.2")))
	assert.Empty(t, callerAddress(context.Background()))
}
