package grpcapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type stubStationRepo struct {
	addErr   error
	locErr   error
	stations map[string]stations.Station
}

func (r *stubStationRepo) AddMetadata(_ context.Context, st stations.Station) error {
	if r.addErr != nil {
		return r.addErr
	}

	if r.stations == nil {
		r.stations = map[string]stations.Station{}
	}

	r.stations[st.ID] = st

	return nil
}
func (r *stubStationRepo) SetLocation(context.Context, stations.Station) error  { return r.locErr }
func (r *stubStationRepo) SetLoad(context.Context, string, stations.Load) error { return nil }
func (r *stubStationRepo) SetLibraryHash(context.Context, string, string) error { return nil }
func (r *stubStationRepo) SetConnection(context.Context, string, bool) error    { return nil }
func (r *stubStationRepo) SetAvailable(context.Context, string, bool) error     { return nil }
func (r *stubStationRepo) ReadyStations(context.Context, []string) ([]string, error) {
	return nil, nil
}

func (r *stubStationRepo) Positions(context.Context, []string) (map[string]stations.GeoLocation, error) {
	return nil, nil
}

func (r *stubStationRepo) GetStation(_ context.Context, id string) (stations.Station, error) {
	return r.stations[id], nil
}
func (r *stubStationRepo) DeleteMetadata(context.Context, string) error { return nil }
func (r *stubStationRepo) ListStations(context.Context) ([]string, error) {
	return nil, nil
}

type fakeStationDataStream struct {
	pb.StationNodeHub_StreamDataServer
	ctx     context.Context
	recvCh  chan dataRecv
	sent    []*pb.HubMessage
	sendErr error
}

type dataRecv struct {
	msg *pb.StationMessage
	err error
}

func (s *fakeStationDataStream) Context() context.Context { return s.ctx }
func (s *fakeStationDataStream) Recv() (*pb.StationMessage, error) {
	r, ok := <-s.recvCh
	if !ok {
		return nil, io.EOF
	}

	return r.msg, r.err
}

func (s *fakeStationDataStream) Send(msg *pb.HubMessage) error {
	if s.sendErr != nil {
		return s.sendErr
	}

	s.sent = append(s.sent, msg)

	return nil
}

type fakeStationSigStream struct {
	pb.StationNodeHub_StreamSignalingWebRTCServer
	ctx     context.Context
	recvCh  chan recvResult
	sent    []*pbWebRTC.WrtcSignalingMessage
	sendErr error
}

func (s *fakeStationSigStream) Context() context.Context { return s.ctx }
func (s *fakeStationSigStream) Recv() (*pbWebRTC.WrtcSignalingMessage, error) {
	r, ok := <-s.recvCh
	if !ok {
		return nil, io.EOF
	}

	return r.msg, r.err
}

func (s *fakeStationSigStream) Send(msg *pbWebRTC.WrtcSignalingMessage) error {
	if s.sendErr != nil {
		return s.sendErr
	}

	s.sent = append(s.sent, msg)

	return nil
}

type fakePutSavesStream struct {
	pb.StationNodeHub_PutSavesServer
	ctx    context.Context
	recvCh chan savesRecv
	stored *pb.SavesStored
}

type savesRecv struct {
	chunk *pb.SavesChunk
	err   error
}

func (s *fakePutSavesStream) Context() context.Context { return s.ctx }
func (s *fakePutSavesStream) Recv() (*pb.SavesChunk, error) {
	r, ok := <-s.recvCh
	if !ok {
		return nil, io.EOF
	}

	return r.chunk, r.err
}

func (s *fakePutSavesStream) SendAndClose(res *pb.SavesStored) error {
	s.stored = res
	return nil
}

type fakeGetSavesStream struct {
	pb.StationNodeHub_GetSavesServer
	ctx     context.Context
	chunks  []*pb.SavesChunk
	sendErr error
}

func (s *fakeGetSavesStream) Context() context.Context { return s.ctx }
func (s *fakeGetSavesStream) Send(chunk *pb.SavesChunk) error {
	if s.sendErr != nil {
		return s.sendErr
	}

	s.chunks = append(s.chunks, chunk)

	return nil
}

type nonTCPAddr string

func (a nonTCPAddr) Network() string { return "custom" }
func (a nonTCPAddr) String() string  { return string(a) }

func newTestStationHub(t *testing.T, repo *stubStationRepo) (*hubStationAPI, *stations.Lifecycle, *stations.CommandService, *stations.SignalingService, *play.Service) {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	meta := stations.NewMetadataService(log, repo)
	cmds := stations.NewCommandService(log, &ids{}, time.Second, 0)
	sig := stations.NewSignalingService(log, time.Minute)
	cat := &stubCatalog{}
	lib := library.NewService(log, cat)
	lc := stations.NewLifecycle(log, "hub-1", meta, cmds, sig, lib, &ids{})
	p := play.NewService(log, lib, meta, cmds, lc, &sigSessionRouter{}, &ids{}, players{}, nil)
	api := NewHubStationAPI(lc, p, nil)

	return api, lc, cmds, sig, p
}

func TestStationAPI_RegisterCallerHelpersAndErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := &stubStationRepo{}
	api, _, _, _, p := newTestStationHub(t, repo)
	api.Register(grpc.NewServer())

	// callerAddress & stationName edge cases.
	assert.Empty(t, callerAddress(ctx))
	assert.Equal(t, "10.0.0.5", callerAddress(peer.NewContext(ctx, &peer.Peer{Addr: nonTCPAddr("10.0.0.5:1234")})))
	assert.Empty(t, callerAddress(peer.NewContext(ctx, &peer.Peer{Addr: nonTCPAddr("no-port")})))
	assert.Empty(t, stationName(ctx))
	assert.Empty(t, stationName(metadata.NewIncomingContext(ctx, metadata.Pairs("other", "v"))))

	// toProtoMode & savesError & commandChannelError.
	assert.Equal(t, pb.Mode_MODE_CIRCLE, toProtoMode(play.ModeCircle))
	assert.Equal(t, pb.Mode_MODE_STEAM, toProtoMode(play.ModeSteam))
	assert.Equal(t, codes.InvalidArgument, status.Code(savesError(saves.ErrBadUser)))
	assert.Equal(t, codes.ResourceExhausted, status.Code(savesError(saves.ErrTooLarge)))
	assert.Equal(t, codes.PermissionDenied, status.Code(savesError(saves.ErrDeleted)))
	assert.Equal(t, codes.Internal, status.Code(savesError(errors.New("io"))))
	assert.Equal(t, codes.NotFound, status.Code(commandChannelError(stations.ErrStationNotFound)))
	assert.Equal(t, codes.Internal, status.Code(commandChannelError(errors.New("other"))))

	// RegisterStation: no peer -> InvalidArgument; banned -> PermissionDenied; repo error -> Internal; success -> Mode.
	_, err := api.RegisterStation(ctx, &pb.RegisterRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	stCtx := from("10.0.0.1")

	api.WithBanned(func(context.Context, string) (bool, error) { return true, nil })
	_, err = api.RegisterStation(stCtx, &pb.RegisterRequest{})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	api.WithBanned(func(context.Context, string) (bool, error) { return false, errors.New("ban check fail") })
	_, err = api.RegisterStation(stCtx, &pb.RegisterRequest{})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	api.WithBanned(func(context.Context, string) (bool, error) { return false, nil })

	repo.addErr = errors.New("redis down")
	_, err = api.RegisterStation(stCtx, &pb.RegisterRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	repo.addErr = nil

	p.WithMode(play.ModeSteam)

	resp, err := api.RegisterStation(stCtx, &pb.RegisterRequest{})
	require.NoError(t, err)
	assert.True(t, resp.GetSuccess())
	assert.NotEmpty(t, resp.GetStationName())
	assert.Equal(t, pb.Mode_MODE_STEAM, resp.GetMode())
}

func TestStationAPI_StreamDataAndSignalingStreams(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := &stubStationRepo{}
	api, lc, cmds, _, _ := newTestStationHub(t, repo)
	stCtx := from("10.0.0.1")

	regResp, err := api.RegisterStation(stCtx, &pb.RegisterRequest{})
	require.NoError(t, err)

	stName := regResp.GetStationName()

	// StreamData: initial Recv error, empty station_name, foreign caller.
	dsErr := &fakeStationDataStream{ctx: stCtx, recvCh: make(chan dataRecv, 1)}
	dsErr.recvCh <- dataRecv{err: errors.New("boom")}

	assert.Equal(t, codes.Internal, status.Code(api.StreamData(dsErr)))

	dsEmpty := &fakeStationDataStream{ctx: stCtx, recvCh: make(chan dataRecv, 1)}
	dsEmpty.recvCh <- dataRecv{msg: &pb.StationMessage{}}

	assert.Equal(t, codes.InvalidArgument, status.Code(api.StreamData(dsEmpty)))

	dsUnknown := &fakeStationDataStream{ctx: stCtx, recvCh: make(chan dataRecv, 1)}
	dsUnknown.recvCh <- dataRecv{msg: &pb.StationMessage{StationName: "no-such"}}

	assert.Equal(t, codes.NotFound, status.Code(api.StreamData(dsUnknown)))

	dsForeign := &fakeStationDataStream{ctx: from("10.0.0.2"), recvCh: make(chan dataRecv, 1)}
	dsForeign.recvCh <- dataRecv{msg: &pb.StationMessage{StationName: stName}}

	assert.Equal(t, codes.PermissionDenied, status.Code(api.StreamData(dsForeign)))

	// StreamData full run: nil message, library reports (queue replacement), unknown task (error logged), MarkStationConnected error logged, then EOF -> disconnect.
	repo.locErr = errors.New("loc fail")

	dsFull := &fakeStationDataStream{ctx: stCtx, recvCh: make(chan dataRecv, 8)}
	dsFull.recvCh <- dataRecv{msg: &pb.StationMessage{StationName: stName}}

	dsFull.recvCh <- dataRecv{msg: nil}

	dsFull.recvCh <- dataRecv{msg: &pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{
			StationTaskData: &pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_GamesWithHash{GamesWithHash: &pbGame.GamesWithHash{GamesHash: "h1"}}},
		},
	}}

	dsFull.recvCh <- dataRecv{msg: &pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{
			StationTaskData: &pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_GamesWithHash{GamesWithHash: &pbGame.GamesWithHash{GamesHash: "h2"}}},
		},
	}}

	dsFull.recvCh <- dataRecv{msg: &pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{
			StationTaskData: &pbTasks.TaskMessage{},
		},
	}}

	time.AfterFunc(25*time.Millisecond, func() { close(dsFull.recvCh) })
	require.ErrorIs(t, api.StreamData(dsFull), io.EOF)

	repo.locErr = nil

	// writeCommands direct edge cases: nil skipped, command sent, Send error stops, ctx.Done stops.
	chCmd := make(chan *stations.CommandMessage, 3)
	chCmd <- nil

	chCmd <- &stations.CommandMessage{ID: "c1", CommandType: stations.CommandTypeRecalculateResources}

	chCmd <- &stations.CommandMessage{ID: "c2", CommandType: stations.CommandType("unknown")}

	dsWrite := &fakeStationDataStream{ctx: ctx}
	writeCommands(ctx, chCmd, NewCommandStreamWriter(dsWrite))
	require.Len(t, dsWrite.sent, 1)

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	writeCommands(canceledCtx, make(chan *stations.CommandMessage), NewCommandStreamWriter(dsWrite))

	// receiveStationMessages with canceled ctx returns ctx.Err().
	require.ErrorIs(t, api.receiveStationMessages(canceledCtx, slog.New(slog.DiscardHandler), dsWrite, stName, nil), context.Canceled)

	// Re-register station for StreamSignalingWebRTC tests.
	regResp2, err := api.RegisterStation(stCtx, &pb.RegisterRequest{})
	require.NoError(t, err)

	stName2 := regResp2.GetStationName()

	// StreamSignalingWebRTC: initial Recv error, empty station_name, checkCaller error.
	ssErr := &fakeStationSigStream{ctx: stCtx, recvCh: make(chan recvResult, 1)}
	ssErr.recvCh <- recvResult{err: errors.New("boom")}

	assert.Equal(t, codes.Internal, status.Code(api.StreamSignalingWebRTC(ssErr)))

	ssEmpty := &fakeStationSigStream{ctx: stCtx, recvCh: make(chan recvResult, 1)}
	ssEmpty.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{}}

	assert.Equal(t, codes.InvalidArgument, status.Code(api.StreamSignalingWebRTC(ssEmpty)))

	ssForeign := &fakeStationSigStream{ctx: from("10.0.0.2"), recvCh: make(chan recvResult, 1)}
	ssForeign.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{StationName: stName2}}

	assert.Equal(t, codes.PermissionDenied, status.Code(api.StreamSignalingWebRTC(ssForeign)))

	// StreamSignalingWebRTC full run: nil skipped, empty session_id skipped, valid message routed (routeErr logged), EOF.
	ssFull := &fakeStationSigStream{ctx: stCtx, recvCh: make(chan recvResult, 6)}
	ssFull.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{StationName: stName2}}

	ssFull.recvCh <- recvResult{msg: nil}

	ssFull.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{}}

	ssFull.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER}}

	time.AfterFunc(25*time.Millisecond, func() { close(ssFull.recvCh) })
	require.NoError(t, api.StreamSignalingWebRTC(ssFull))

	_ = lc
	_ = cmds

	// stationToClients: non-EOF Recv error, and successful route.
	recvBoom := errors.New("recv fail")

	ssRecvBoom := &fakeStationSigStream{ctx: ctx, recvCh: make(chan recvResult, 1)}
	ssRecvBoom.recvCh <- recvResult{err: recvBoom}

	require.ErrorIs(t, api.stationToClients(ctx, slog.New(slog.DiscardHandler), ssRecvBoom, stName2), recvBoom)

	ssRouteOK := &fakeStationSigStream{ctx: ctx, recvCh: make(chan recvResult, 2)}
	ssRouteOK.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER}}

	close(ssRouteOK.recvCh)

	pRoute := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, &sigSessionRouter{
		sess: play.SessionInfo{SessionID: "s1", StationName: stName2},
	}, nil, players{}, nil)
	apiRoute := NewHubStationAPI(lc, pRoute, nil)
	require.NoError(t, apiRoute.stationToClients(ctx, slog.New(slog.DiscardHandler), ssRouteOK, stName2))

	// clientsToStation: closed channel, nil skipped, empty StationName filled, Send success, Send error, ctx.Done.
	log := slog.New(slog.DiscardHandler)
	chClosed := make(chan *stations.WebRTCSignalingMessage)
	close(chClosed)
	require.NoError(t, clientsToStation(ctx, log, stName2, chClosed, NewSignalingStreamWriter(&fakeStationSigStream{ctx: ctx})))

	chOK := make(chan *stations.WebRTCSignalingMessage, 1)
	chOK <- &stations.WebRTCSignalingMessage{SessionID: "s1", MessageType: stations.WebRTCSignalingMessageTypeClose}

	close(chOK)

	ssOK := &fakeStationSigStream{ctx: ctx}
	require.NoError(t, clientsToStation(ctx, log, stName2, chOK, NewSignalingStreamWriter(ssOK)))
	require.Len(t, ssOK.sent, 1)

	chMsg := make(chan *stations.WebRTCSignalingMessage, 2)
	chMsg <- nil

	chMsg <- &stations.WebRTCSignalingMessage{SessionID: "s1", MessageType: stations.WebRTCSignalingMessageTypeClose}

	sendBoom := errors.New("send fail")
	require.ErrorIs(t, clientsToStation(ctx, log, stName2, chMsg, NewSignalingStreamWriter(&fakeStationSigStream{ctx: ctx, sendErr: sendBoom})), sendBoom)
	assert.ErrorIs(t, clientsToStation(canceledCtx, log, stName2, make(chan *stations.WebRTCSignalingMessage), NewSignalingStreamWriter(&fakeStationSigStream{ctx: ctx})), context.Canceled)
}

//nolint:paralleltest // shares test Redis DB
func TestStationAPI_PutAndGetSaves_PlainSealedRevokedAndForgotten(t *testing.T) {
	ctx := context.Background()
	rc := openTestRedis(t, 10)
	keys := playerkeys.New(rc)

	saveDir := t.TempDir()
	saveStore, err := saves.NewStore(saveDir, 1<<20)
	require.NoError(t, err)

	log := slog.New(slog.DiscardHandler)
	meta := stations.NewMetadataService(log, &stubStationRepo{})
	cmds := stations.NewCommandService(log, &ids{}, time.Second, 0)
	sig := stations.NewSignalingService(log, time.Minute)
	lc := stations.NewLifecycle(log, "hub-1", meta, cmds, sig, nil, &ids{})

	grants := saves.NewGrants()
	p := play.NewService(log, nil, meta, cmds, lc, &sigSessionRouter{}, &ids{}, players{}, grants)

	api := NewHubStationAPI(lc, p, saveStore)

	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "st-1", Address: "10.0.0.1"}))

	stCtx := metadata.NewIncomingContext(from("10.0.0.1"), metadata.Pairs(stationNameKey, "st-1"))

	// Without grant -> PermissionDenied on PutSaves and GetSaves.
	psForbidden := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 1)}
	psForbidden.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1"}}

	assert.Equal(t, codes.PermissionDenied, status.Code(api.PutSaves(psForbidden)))
	assert.Equal(t, codes.PermissionDenied, status.Code(api.GetSaves(&pb.SavesRequest{User: "user_1"}, &fakeGetSavesStream{ctx: stCtx})))

	// Grant access for user_1 on st-1.
	grants.Grant(ctx, "user_1", "st-1", time.Minute)

	// PutSaves initial Recv error -> InvalidArgument.
	psRecvErr := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 1)}
	psRecvErr.recvCh <- savesRecv{err: errors.New("boom")}

	assert.Equal(t, codes.InvalidArgument, status.Code(api.PutSaves(psRecvErr)))

	// GetSaves with no saves -> UpToDate: true.
	gsEmpty := &fakeGetSavesStream{ctx: stCtx}
	require.NoError(t, api.GetSaves(&pb.SavesRequest{User: "user_1"}, gsEmpty))
	require.Len(t, gsEmpty.chunks, 1)
	assert.True(t, gsEmpty.chunks[0].GetUpToDate())

	// Sealed upload when h.keys == nil -> FailedPrecondition.
	psNoKeys := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 1)}
	psNoKeys.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", ArchiveVersion: 1}}

	assert.Equal(t, codes.FailedPrecondition, status.Code(api.PutSaves(psNoKeys)))

	// Plain upload success (2 chunks), then GetSaves with HaveVersion >= version and HaveVersion < version, and Send error.
	psPlain := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 3)}
	psPlain.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", Data: []byte("hello ")}}

	psPlain.recvCh <- savesRecv{chunk: &pb.SavesChunk{Data: []byte("world")}}

	close(psPlain.recvCh)
	require.NoError(t, api.PutSaves(psPlain))
	require.NotNil(t, psPlain.stored)
	v1 := psPlain.stored.GetVersion()

	gsUpToDate := &fakeGetSavesStream{ctx: stCtx}
	require.NoError(t, api.GetSaves(&pb.SavesRequest{User: "user_1", HaveVersion: v1}, gsUpToDate))
	assert.True(t, gsUpToDate.chunks[0].GetUpToDate())

	gsData := &fakeGetSavesStream{ctx: stCtx}
	require.NoError(t, api.GetSaves(&pb.SavesRequest{User: "user_1"}, gsData))
	require.NotEmpty(t, gsData.chunks)
	assert.Equal(t, []byte("hello world"), gsData.chunks[0].GetData())

	sendBoom := errors.New("send boom")
	require.ErrorIs(t, api.GetSaves(&pb.SavesRequest{User: "user_1"}, &fakeGetSavesStream{ctx: stCtx, sendErr: sendBoom}), sendBoom)

	// PutSaves mid-stream Recv error -> Internal.
	psMidErr := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 2)}
	psMidErr.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", Data: []byte("part")}}

	psMidErr.recvCh <- savesRecv{err: errors.New("stream broke")}

	assert.Equal(t, codes.Internal, status.Code(api.PutSaves(psMidErr)))

	// Attach playerkeys: add a device, then plain upload -> FailedPrecondition (ErrSavesNotSealed).
	api.WithPlayerKeys(keys)

	pid := newPlayerIdentity(t)
	reqDev := pid.browserOn(t, "Phone", "s", "s")
	reqDev.IdentityKey = pid.public(t)
	dev, err := keys.AddDevice(ctx, "user_1", playerkeys.Device{
		Name: reqDev.GetName(), Kind: reqDev.GetKind(), PublicKey: reqDev.GetPublicKey(),
		Endorsement: reqDev.GetEndorsement(), WrappedIdentity: reqDev.GetWrappedIdentity(),
		Session: "s",
	}, reqDev.GetIdentityKey())
	require.NoError(t, err)

	psPlainBlocked := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 1)}
	psPlainBlocked.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", Data: []byte("plain")}}

	assert.Equal(t, codes.FailedPrecondition, status.Code(api.PutSaves(psPlainBlocked)))

	// Sealed upload without pending -> FailedPrecondition (ErrSavesNotSealable).
	psNoPend := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 1)}
	psNoPend.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", ArchiveVersion: 7}}

	assert.Equal(t, codes.FailedPrecondition, status.Code(api.PutSaves(psNoPend)))

	// Sealed upload with pending (including a revoked device wrap -> dropRevokedWraps removes it).
	require.NoError(t, keys.SetPending(ctx, "user_1", playerkeys.Pending{
		ArchiveVersion: 7,
		Wraps:          map[string][]byte{dev.ID: []byte("w-dev")},
	}))
	// Test dropRevokedWraps directly with an extra unknown device wrap so it removes the revoked wrap.
	psSealed := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 2)}
	psSealed.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", ArchiveVersion: 7, Data: []byte("sealed-bytes")}}

	close(psSealed.recvCh)
	require.NoError(t, api.PutSaves(psSealed))
	require.NoError(t, api.dropRevokedWraps(ctx, "user_1", &saves.ArchiveKeys{
		ArchiveVersion: 7,
		Wraps:          map[string][]byte{"revoked-dev": []byte("w")},
	}))

	// GetSaves on sealed copy sets ArchiveVersion.
	gsSealed := &fakeGetSavesStream{ctx: stCtx}
	require.NoError(t, api.GetSaves(&pb.SavesRequest{User: "user_1"}, gsSealed))
	assert.Equal(t, uint64(7), gsSealed.chunks[0].GetArchiveVersion())

	// Forgotten player: PutSaves deletes what was just uploaded and returns PermissionDenied.
	require.NoError(t, p.AdminForgetSaves(ctx, 1))
	require.NoError(t, keys.SetPending(ctx, "user_1", playerkeys.Pending{
		ArchiveVersion: 8,
		Wraps:          map[string][]byte{dev.ID: []byte("w-dev")},
	}))

	psForgotten := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 2)}
	psForgotten.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_1", ArchiveVersion: 8, Data: []byte("x")}}

	close(psForgotten.recvCh)
	assert.Equal(t, codes.PermissionDenied, status.Code(api.PutSaves(psForgotten)))

	// GetSaves with bad user name (granted) -> InvalidArgument (OpenSealed non-ErrNoSaves error).
	grants.Grant(ctx, "bad user", "st-1", time.Minute)
	assert.Equal(t, codes.InvalidArgument, status.Code(api.GetSaves(&pb.SavesRequest{User: "bad user"}, &fakeGetSavesStream{ctx: stCtx})))

	// PutSaves with too-large data closes pipe early while writer is writing -> ResourceExhausted.
	grants.Grant(ctx, "user_2", "st-1", time.Minute)

	smallStore, err := saves.NewStore(t.TempDir(), 5)
	require.NoError(t, err)

	apiSmall := NewHubStationAPI(lc, p, smallStore)

	psTooBig1 := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 2)}
	psTooBig1.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_2", Data: []byte("1234567890")}}

	close(psTooBig1.recvCh)
	assert.Equal(t, codes.ResourceExhausted, status.Code(apiSmall.PutSaves(psTooBig1)))

	psTooBig2 := &fakePutSavesStream{ctx: stCtx, recvCh: make(chan savesRecv, 3)}
	psTooBig2.recvCh <- savesRecv{chunk: &pb.SavesChunk{User: "user_2", Data: []byte("123")}}

	psTooBig2.recvCh <- savesRecv{chunk: &pb.SavesChunk{Data: []byte("45678901234567890")}}

	close(psTooBig2.recvCh)
	assert.Equal(t, codes.ResourceExhausted, status.Code(apiSmall.PutSaves(psTooBig2)))

	// Closed Redis exercises uploadKeys & dropRevokedWraps storage errors.
	_ = rc.Close()
	_, err = api.uploadKeys(ctx, &pb.SavesChunk{User: "user_1", ArchiveVersion: 0})
	assert.Equal(t, codes.Internal, status.Code(err))
	require.Error(t, api.dropRevokedWraps(ctx, "user_1", &saves.ArchiveKeys{Wraps: map[string][]byte{"d": []byte("w")}}))

	// PutSaves when dropRevokedWraps fails (Redis closed after uploadKeys, or via sealed upload with closed Redis? No, uploadKeys needs Redis).
	// RegisterStationForSignaling error when station is in registry only (not in local commands).
	regOnly := &stubRegAddr{addr: map[string]string{"remote-st": "10.0.0.1"}}
	lc.WithRegistry(regOnly)

	ssRemote := &fakeStationSigStream{ctx: stCtx, recvCh: make(chan recvResult, 1)}
	ssRemote.recvCh <- recvResult{msg: &pbWebRTC.WrtcSignalingMessage{StationName: "remote-st"}}

	assert.Equal(t, codes.NotFound, status.Code(api.StreamSignalingWebRTC(ssRemote)))
}

type stubRegAddr struct {
	addr map[string]string
}

func (r *stubRegAddr) Register(context.Context, stations.Station, string) error { return nil }
func (r *stubRegAddr) RenewLease(context.Context, string, string) error         { return nil }
func (r *stubRegAddr) HasOwner(context.Context, string) (bool, error)           { return false, nil }

func (r *stubRegAddr) Owner(context.Context, string) (string, bool, error) { return "", false, nil }

func (r *stubRegAddr) Address(_ context.Context, id string) (string, bool, error) {
	a, ok := r.addr[id]
	return a, ok, nil
}
func (r *stubRegAddr) SetDetached(context.Context, string, bool, uint64) error { return nil }
func (r *stubRegAddr) DetachedAt(context.Context, string) (map[string]uint64, error) {
	return nil, nil
}
func (r *stubRegAddr) Unregister(context.Context, string) error { return nil }
