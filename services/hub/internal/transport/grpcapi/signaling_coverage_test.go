package grpcapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type stubPlaces struct {
	lat, lon float64
	ok       bool
}

func (p stubPlaces) Locate(string) (float64, float64, bool) {
	return p.lat, p.lon, p.ok
}

type fakeClientSigStream struct {
	pb.GatewayHub_StreamSignalingWebRTCServer
	ctx     context.Context
	recvCh  chan recvResult
	mu      sync.Mutex
	sent    []*pbWebRTC.WrtcSignalingMessage
	sendErr error
}

type recvResult struct {
	msg *pbWebRTC.WrtcSignalingMessage
	err error
}

func (s *fakeClientSigStream) Context() context.Context { return s.ctx }
func (s *fakeClientSigStream) Recv() (*pbWebRTC.WrtcSignalingMessage, error) {
	r, ok := <-s.recvCh
	if !ok {
		return nil, io.EOF
	}

	return r.msg, r.err
}

func (s *fakeClientSigStream) Send(msg *pbWebRTC.WrtcSignalingMessage) error {
	if s.sendErr != nil {
		return s.sendErr
	}

	s.mu.Lock()
	s.sent = append(s.sent, msg)
	s.mu.Unlock()

	return nil
}

func (s *fakeClientSigStream) sentLen() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.sent)
}

type sigSessionRouter struct {
	stubSessionRouter
	sess         play.SessionInfo
	getErr       error
	attachStream *play.WebRTCSignalingStream
	attachErr    error
	routedToSt   []*stations.WebRTCSignalingMessage
	routeErr     error
}

func (s *sigSessionRouter) GetSession(context.Context, string) (play.SessionInfo, error) {
	return s.sess, s.getErr
}

func (s *sigSessionRouter) AttachClient(context.Context, string) (*play.WebRTCSignalingStream, error) {
	return s.attachStream, s.attachErr
}

func (s *sigSessionRouter) RouteToStation(_ context.Context, msg *stations.WebRTCSignalingMessage) error {
	if s.routeErr != nil {
		return s.routeErr
	}

	s.routedToSt = append(s.routedToSt, msg)

	return nil
}

func TestSignalingAPI_BindPlayerIceServersAndErrorMappers(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	pNorm := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, &sigSessionRouter{}, nil, players{}, nil)
	pFail := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, &sigSessionRouter{}, nil, failingPlayers{err: errors.New("auth down")}, nil)

	iceCfg := ice.Config{StunURLs: []string{"stun:stun.example.com:3478"}}
	api := NewHubSignalingAPI(pNorm, stubPlaces{lat: 52.37, lon: 4.9, ok: true}, iceCfg)
	api.Register(grpc.NewServer())

	authCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(
		"grpcgateway-cookie", "access_token=good; session_id=s",
		"x-forwarded-for", "198.51.100.1",
	))

	// IceServers: unauth, internal auth error, success.
	_, err := api.IceServers(ctx, &pb.IceServersRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = NewHubSignalingAPI(pFail, stubPlaces{}, iceCfg).IceServers(authCtx, &pb.IceServersRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	iceResp, err := api.IceServers(authCtx, &pb.IceServersRequest{})
	require.NoError(t, err)
	require.Len(t, iceResp.GetIceServers(), 1)

	// BindPlayer validation: stranger gets Unauthenticated, auth failure gets Internal, logged-in gets InvalidArgument.
	_, err = api.BindPlayer(ctx, &pb.BindPlayerRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = NewHubSignalingAPI(pFail, stubPlaces{}, iceCfg).BindPlayer(authCtx, &pb.BindPlayerRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.BindPlayer(authCtx, &pb.BindPlayerRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// BindPlayer -> bindError (game not found in library -> NotFound).
	cat := &stubCatalog{}
	libSvc := library.NewService(slog.New(slog.DiscardHandler), cat)
	pWithLib := play.NewService(slog.New(slog.DiscardHandler), libSvc, nil, nil, nil, &sigSessionRouter{}, &ids{}, players{}, nil)
	apiLib := NewHubSignalingAPI(pWithLib, stubPlaces{lat: 52.37, lon: 4.9, ok: true}, iceCfg)

	validBindReq := &pb.BindPlayerRequest{
		GameId: "00000000-0000-0000-0000-000000000001",
		PlayerEnv: &pbSession.PlayerEnv{
			Platform:      pbSession.Platform(1),
			InputType:     pbSession.Input(1),
			DisplayWidth:  1920,
			DisplayHeight: 1080,
		},
	}
	_, err = apiLib.BindPlayer(authCtx, validBindReq)
	assert.Equal(t, codes.NotFound, status.Code(err))

	// BindPlayer happy path when player already has an active session in router.
	router := &sigSessionRouter{
		stubSessionRouter: stubSessionRouter{
			byOwner: map[int64]play.SessionInfo{
				1: {SessionID: "existing-sess", GameID: validBindReq.GetGameId(), OwnerID: 1},
			},
		},
	}
	pExisting := play.NewService(slog.New(slog.DiscardHandler), libSvc, nil, nil, nil, router, &ids{}, players{}, nil)
	apiExisting := NewHubSignalingAPI(pExisting, stubPlaces{lat: 52.37, lon: 4.9, ok: true}, iceCfg)
	bindResp, err := apiExisting.BindPlayer(authCtx, validBindReq)
	require.NoError(t, err)
	assert.True(t, bindResp.GetSuccess())
	assert.Equal(t, "existing-sess", bindResp.GetSessionId())

	// Exhaustive regression checks for bindError, connectPlayerError, and tooManyRequests.
	assert.Equal(t, codes.Unauthenticated, status.Code(bindError(play.ErrUnauthenticated)))
	assert.Equal(t, codes.ResourceExhausted, status.Code(bindError(apperror.Wrap(play.ErrTooManyPlays, apperror.New("p", "L", "l").AddFields(apperror.ErrorFields{"retry_after": "5"})))))
	assert.Equal(t, codes.NotFound, status.Code(bindError(play.ErrGameNotFound)))
	assert.Equal(t, codes.FailedPrecondition, status.Code(bindError(play.ErrSteamNotLinked)))
	assert.Equal(t, codes.FailedPrecondition, status.Code(bindError(play.ErrSteamLibraryHidden)))
	assert.Equal(t, codes.PermissionDenied, status.Code(bindError(play.ErrGameNotOwned)))
	assert.Equal(t, codes.Unavailable, status.Code(bindError(play.ErrStationSteamNotReady)))
	assert.Equal(t, codes.FailedPrecondition, status.Code(bindError(play.ErrPlayerHasSession)))
	assert.Equal(t, codes.Unavailable, status.Code(bindError(play.ErrNoStationsAvailable)))
	assert.Equal(t, codes.Unavailable, status.Code(bindError(play.ErrNoOptimalStationsFound)))
	assert.Equal(t, codes.Unavailable, status.Code(bindError(play.ErrFailedToBindPlayerToStation)))
	assert.Equal(t, codes.Internal, status.Code(bindError(errors.New("other"))))

	assert.Equal(t, codes.Unauthenticated, status.Code(connectPlayerError(play.ErrUnauthenticated)))
	assert.Equal(t, codes.Canceled, status.Code(connectPlayerError(context.Canceled)))
	assert.Equal(t, codes.FailedPrecondition, status.Code(connectPlayerError(play.ErrPlayerAlreadyConnected)))
	assert.Equal(t, codes.NotFound, status.Code(connectPlayerError(play.ErrPlaySessionNotFound)))
	assert.Equal(t, codes.Unavailable, status.Code(connectPlayerError(errors.New("other"))))
}

func TestSignalingAPI_StreamSignalingWebRTC(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	authCtx := withCookies("access_token=good; session_id=s")

	router := &sigSessionRouter{
		sess: play.SessionInfo{SessionID: "s1", OwnerID: 1, StationName: "st-1"},
	}
	cmds := stations.NewCommandService(slog.New(slog.DiscardHandler), &ids{}, time.Second, 0)
	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "st-1"}))

	cmdCh := make(chan *stations.CommandMessage, 4)

	require.NoError(t, cmds.SetStationCommandChannel(ctx, "st-1", cmdCh))
	go func() {
		for cmd := range cmdCh {
			_ = cmds.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{
				ID: cmd.ID, Status: stations.CommandStatusCompleted,
			})
		}
	}()

	t.Cleanup(func() { close(cmdCh) })

	sig := stations.NewSignalingService(slog.New(slog.DiscardHandler), time.Minute)
	lc := stations.NewLifecycle(slog.New(slog.DiscardHandler), "hub-1", nil, cmds, sig, nil, nil)
	p := play.NewService(slog.New(slog.DiscardHandler), nil, nil, cmds, lc, router, nil, players{}, nil)
	api := NewHubSignalingAPI(p, nil, ice.Config{})

	// 1. Initial Recv error -> Internal.
	stRecvErr := &fakeClientSigStream{ctx: authCtx, recvCh: make(chan recvResult, 1)}
	stRecvErr.recvCh <- recvResult{err: errors.New("boom")}

	assert.Equal(t, codes.Internal, status.Code(api.StreamSignalingWebRTC(stRecvErr)))

	// 2. Empty session_id -> InvalidArgument.
	stNoSess := &fakeClientSigStream{ctx: authCtx, recvCh: make(chan recvResult, 1)}
	stNoSess.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{}}

	assert.Equal(t, codes.InvalidArgument, status.Code(api.StreamSignalingWebRTC(stNoSess)))

	// 3. ConnectPlayer error -> NotFound.
	router.attachErr = play.ErrPlaySessionNotFound

	stNotFound := &fakeClientSigStream{ctx: authCtx, recvCh: make(chan recvResult, 1)}
	stNotFound.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{SessionId: "s1"}}

	assert.Equal(t, codes.NotFound, status.Code(api.StreamSignalingWebRTC(stNotFound)))

	router.attachErr = nil

	// 4. Full stream: firstMsg with SDP, nil msg skipped, msg without SessionId filled, StationToClientCh nil skipped + offer sent, then EOF.
	stToClient := make(chan *stations.WebRTCSignalingMessage, 4)
	router.attachStream = &play.WebRTCSignalingStream{SessionID: "s1", StationName: "st-1", StationToClientCh: stToClient}

	stFull := &fakeClientSigStream{ctx: authCtx, recvCh: make(chan recvResult, 6)}
	stFull.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{
		SessionId:   "s1",
		MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
		Payload:     &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "sdp"}},
	}}

	stFull.recvCh <- recvResult{msg: nil}

	stFull.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE}}

	stToClient <- nil

	stToClient <- &stations.WebRTCSignalingMessage{
		SessionID:          "s1",
		MessageType:        stations.WebRTCSignalingMessageTypeOffer,
		SessionDescription: &stations.SessionDescription{SDP: "offer-sdp", Type: "offer"},
	}

	go func() {
		assert.Eventually(t, func() bool { return stFull.sentLen() == 1 }, time.Second, 5*time.Millisecond)
		close(stFull.recvCh)
	}()

	require.NoError(t, api.StreamSignalingWebRTC(stFull))
	require.Len(t, router.routedToSt, 2)
	assert.Equal(t, "s1", router.routedToSt[1].SessionID)
	assert.Equal(t, 1, stFull.sentLen())

	// 5. Route errors logged, non-EOF Recv error returned.
	router.routeErr = errors.New("route fail")
	router.attachStream = &play.WebRTCSignalingStream{SessionID: "s1", StationName: "st-1", StationToClientCh: make(chan *stations.WebRTCSignalingMessage)}

	stRouteErr := &fakeClientSigStream{ctx: authCtx, recvCh: make(chan recvResult, 3)}
	stRouteErr.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{
		SessionId: "s1",
		Payload:   &pbWebRTC.WrtcSignalingMessage_IceCandidate{IceCandidate: &pbWebRTC.IceCandidate{Candidate: "c"}},
	}}

	stRouteErr.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{SessionId: "s1"}}

	recvBoom := errors.New("recv fail")
	stRouteErr.recvCh <- recvResult{err: recvBoom}

	require.ErrorIs(t, api.StreamSignalingWebRTC(stRouteErr), recvBoom)

	router.routeErr = nil

	// 6. stationToClient direct edge cases: Send error, closed channel, ctx canceled.
	log := slog.New(slog.DiscardHandler)
	chClosed := make(chan *stations.WebRTCSignalingMessage)
	close(chClosed)
	require.NoError(t, stationToClient(ctx, log, &fakeClientSigStream{ctx: ctx}, &play.WebRTCSignalingStream{StationToClientCh: chClosed}))

	chSendErr := make(chan *stations.WebRTCSignalingMessage, 1)
	chSendErr <- &stations.WebRTCSignalingMessage{MessageType: stations.WebRTCSignalingMessageTypeClose}

	sendBoom := errors.New("send fail")
	require.ErrorIs(t, stationToClient(ctx, log, &fakeClientSigStream{ctx: ctx, sendErr: sendBoom}, &play.WebRTCSignalingStream{StationToClientCh: chSendErr}), sendBoom)

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	assert.ErrorIs(t, stationToClient(canceledCtx, log, &fakeClientSigStream{ctx: canceledCtx}, &play.WebRTCSignalingStream{StationToClientCh: make(chan *stations.WebRTCSignalingMessage)}), context.Canceled)
}

// A session no longer there is a warning: a page connects again just after its game ended. Any
// other refusal stays an error.
func TestConnectLevel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, slog.LevelWarn, connectLevel(apperror.Wrap(play.ErrPlaySessionNotFound, ErrInvalidRequest)))
	assert.Equal(t, slog.LevelError, connectLevel(errors.New("redis down")))
	assert.Equal(t, slog.LevelError, connectLevel(play.ErrPlayerAlreadyConnected))
}
