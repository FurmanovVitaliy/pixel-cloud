package grpcapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	pbadmin "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/enroll"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stats"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func openTestRedis(t *testing.T, db int) redisClient.RedisClient {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	raw := redis.NewClient(&redis.Options{Addr: addr, DB: db})
	require.NoError(t, raw.FlushDB(context.Background()).Err())
	_ = raw.Close()

	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host:        host,
		Port:        port,
		DB:          db,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	return client
}

type failingPlayers struct{ err error }

func (f failingPlayers) VerifyPlayer(context.Context, play.Credentials) (play.Player, error) {
	return play.Player{}, f.err
}

func (f failingPlayers) LoginAlive(context.Context, int64, string) (bool, error) {
	return false, f.err
}

type steamPlayers struct{}

func (steamPlayers) VerifyPlayer(context.Context, play.Credentials) (play.Player, error) {
	return play.Player{UserID: 1, SteamID: 76561198000000000}, nil
}

func (steamPlayers) LoginAlive(context.Context, int64, string) (bool, error) {
	return true, nil
}

type stubSteamLib struct {
	lib steam.Library
	err error
}

func (s stubSteamLib) Owned(context.Context, int64, uint64, bool) (steam.Library, error) {
	return s.lib, s.err
}

type stubAchievements struct {
	calls   int
	steamID uint64
	appID   uint32
	err     error
}

func (s *stubAchievements) Achievements(_ context.Context, steamID uint64, appID uint32) (*steam.Achievements, error) {
	s.calls++
	s.steamID, s.appID = steamID, appID

	return &steam.Achievements{Total: 10, Unlocked: 2, Items: []steam.Achievement{{Name: "Explorer", Unlocked: true, UnlockedAt: 99, Icon: "https://x/i.jpg"}}}, s.err
}

type stubSessionRouter struct {
	byOwner map[int64]play.SessionInfo
	err     error
}

func (s *stubSessionRouter) CreateSession(context.Context, string, string, int64, string, string, int64) error {
	return s.err
}

func (s *stubSessionRouter) GetSession(context.Context, string) (play.SessionInfo, error) {
	return play.SessionInfo{}, s.err
}

func (s *stubSessionRouter) FindByOwner(_ context.Context, ownerID int64) (play.SessionInfo, bool, error) {
	if s.err != nil {
		return play.SessionInfo{}, false, s.err
	}

	sess, ok := s.byOwner[ownerID]

	return sess, ok, nil
}

func (s *stubSessionRouter) ListSessions(context.Context) ([]play.SessionInfo, error) {
	return nil, s.err
}
func (s *stubSessionRouter) SetLoginSession(context.Context, string, string) error { return s.err }
func (s *stubSessionRouter) AttachClient(context.Context, string) (*play.WebRTCSignalingStream, error) {
	return nil, s.err
}
func (s *stubSessionRouter) DetachClient(context.Context, string) error { return s.err }
func (s *stubSessionRouter) CloseSession(_ context.Context, sessionID string) error {
	if s.err != nil {
		return s.err
	}

	for k, v := range s.byOwner {
		if v.SessionID == sessionID {
			delete(s.byOwner, k)
		}
	}

	return nil
}
func (s *stubSessionRouter) CloseStationSessions(context.Context, string) error { return s.err }
func (s *stubSessionRouter) SweepExpired(context.Context) error                 { return s.err }
func (s *stubSessionRouter) RouteToClient(context.Context, *stations.WebRTCSignalingMessage) error {
	return s.err
}

func (s *stubSessionRouter) RouteToStation(context.Context, *stations.WebRTCSignalingMessage) error {
	return s.err
}

type stubCatalog struct {
	games []library.Game
	err   error
}

func (s *stubCatalog) Game(_ context.Context, id string) (library.Game, error) {
	if s.err != nil {
		return library.Game{}, s.err
	}

	for i := range s.games {
		if s.games[i].ID == id {
			return s.games[i], nil
		}
	}

	return library.Game{}, library.ErrGameNotFound
}
func (s *stubCatalog) Games(context.Context) ([]library.Game, error) { return s.games, s.err }
func (s *stubCatalog) AddGame(context.Context, library.Game) error   { return nil }
func (s *stubCatalog) ExistsGame(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (s *stubCatalog) CatalogName(context.Context, string) (string, bool, error) {
	return "", false, nil
}
func (s *stubCatalog) RememberCatalogName(context.Context, string, string) error { return nil }
func (s *stubCatalog) ExistsSteamGame(context.Context, uint32) (string, bool, error) {
	return "", false, nil
}
func (s *stubCatalog) DropAll(context.Context) (int, error) { return 0, nil }

//nolint:paralleltest // shares test Redis DB
func TestEnrollAPI_FlowAndErrors(t *testing.T) {
	ctx := context.Background()
	rc := openTestRedis(t, 12)
	en := enroll.New(rc)

	playOK := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	api := NewHubEnrollAPI(playOK, en).(*hubEnrollAPI)
	api.Register(grpc.NewServer())

	// CreateInstallCode: unauthenticated, internal auth error, success.
	_, err := api.CreateInstallCode(ctx, &pb.CreateInstallCodeRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	validKey44 := strings.Repeat("A", 43) + "="
	validKey44B := strings.Repeat("B", 43) + "="
	validFP := "sha-256 " + strings.Repeat("AA:", 31) + "AA"
	validTok1 := strings.Repeat("a", 32)
	validTok2 := strings.Repeat("b", 32)

	playFail := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, failingPlayers{err: errors.New("auth down")}, nil)
	_, err = NewHubEnrollAPI(playFail, en).(*hubEnrollAPI).CreateInstallCode(withCookies("access_token=good; session_id=s"), &pb.CreateInstallCodeRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	codeResp, err := api.CreateInstallCode(withCookies("access_token=good; session_id=s"), &pb.CreateInstallCodeRequest{})
	require.NoError(t, err)
	assert.NotEmpty(t, codeResp.GetCode())

	// Enroll: validation error, bad code, success, duplicate name/token.
	_, err = api.Enroll(ctx, &pb.EnrollRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	peerCtx := peer.NewContext(ctx, &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("198.51.100.10"), Port: 1234}})
	_, err = api.Enroll(peerCtx, &pb.EnrollRequest{
		Code: "WRONG", Name: "st-a", WireguardKey: validKey44, IdentityKey: validKey44, DtlsFingerprint: validFP, Token: validTok1,
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = api.Enroll(peerCtx, &pb.EnrollRequest{
		Code: codeResp.GetCode(), Name: "st-a", WireguardKey: validKey44, IdentityKey: validKey44, DtlsFingerprint: validFP, Token: validTok1,
	})
	require.NoError(t, err)

	code2, _, err := en.CreateCode(ctx, 1, "alice")
	require.NoError(t, err)
	_, err = api.Enroll(peerCtx, &pb.EnrollRequest{
		Code: code2, Name: "st-a", WireguardKey: validKey44B, IdentityKey: validKey44B, DtlsFingerprint: validFP, Token: validTok2,
	})
	assert.Equal(t, codes.AlreadyExists, status.Code(err))

	// EnrollStatus: validation error, unknown token, pending, accepted with tunnel, banned.
	_, err = api.EnrollStatus(ctx, &pb.EnrollStatusRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = api.EnrollStatus(ctx, &pb.EnrollStatusRequest{Token: strings.Repeat("z", 32)})
	assert.Equal(t, codes.NotFound, status.Code(err))

	stResp, err := api.EnrollStatus(ctx, &pb.EnrollStatusRequest{Token: validTok1})
	require.NoError(t, err)
	assert.Equal(t, pb.EnrollState_ENROLL_STATE_PENDING, stResp.GetState())

	list, err := en.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	stID := list[0].ID

	require.NoError(t, en.Accept(ctx, stID, enroll.Tunnel{Address: "10.0.0.2", HubTarget: "hub:443"}, []byte("cert")))
	stResp, err = api.EnrollStatus(ctx, &pb.EnrollStatusRequest{Token: validTok1})
	require.NoError(t, err)
	assert.Equal(t, pb.EnrollState_ENROLL_STATE_ACCEPTED, stResp.GetState())
	assert.Equal(t, "10.0.0.2", stResp.GetTunnel().GetAddress())

	_, err = en.Ban(ctx, stID)
	require.NoError(t, err)
	stResp, err = api.EnrollStatus(ctx, &pb.EnrollStatusRequest{Token: validTok1})
	require.NoError(t, err)
	assert.Equal(t, pb.EnrollState_ENROLL_STATE_BANNED, stResp.GetState())

	// Closed Redis exercises internal error paths for CreateInstallCode, Enroll, and EnrollStatus.
	_ = rc.Close()
	_, err = api.CreateInstallCode(withCookies("access_token=good; session_id=s"), &pb.CreateInstallCodeRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.Enroll(peerCtx, &pb.EnrollRequest{
		Code: "ABCD", Name: "st-b", WireguardKey: validKey44, IdentityKey: validKey44, DtlsFingerprint: validFP, Token: validTok1,
	})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.EnrollStatus(ctx, &pb.EnrollStatusRequest{Token: validTok1})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestReportsAPI_PutListAndGet(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	cmds := stations.NewCommandService(slog.New(slog.DiscardHandler), nil, time.Second, 0)
	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "st-1", Address: "10.0.0.1"}))
	lc := stations.NewLifecycle(slog.New(slog.DiscardHandler), "hub-1", nil, cmds, nil, nil, nil)

	stationAPI := NewHubStationAPI(lc, nil, nil)
	adminAPI := NewHubAdminAPI(nil, lc, nil, nil, nil).(*hubAdminAPI)

	// Without reports store configured.
	_, err := stationAPI.PutSessionReport(ctx, &pb.SessionReport{})
	assert.Equal(t, codes.Unimplemented, status.Code(err))
	listResp, err := adminAPI.ListSessionReports(ctx, &pbadmin.ListSessionReportsRequest{})
	require.NoError(t, err)
	assert.Empty(t, listResp.GetReports())

	_, err = adminAPI.GetSessionReport(ctx, &pbadmin.GetSessionReportRequest{Id: "x"})
	assert.Equal(t, codes.NotFound, status.Code(err))

	store, err := reports.NewStore(t.TempDir(), 5)
	require.NoError(t, err)
	stationAPI.WithReports(store)
	adminAPI.reports = store

	// Foreign/unknown caller is refused.
	_, err = stationAPI.PutSessionReport(ctx, &pb.SessionReport{})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	stCtx := metadata.NewIncomingContext(from("10.0.0.1"), metadata.Pairs(stationNameKey, "st-1"))
	// Invalid report (empty session_id) -> InvalidArgument.
	_, err = stationAPI.PutSessionReport(stCtx, &pb.SessionReport{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// Valid report with file -> stored, listed, and fetched.
	_, err = stationAPI.PutSessionReport(stCtx, &pb.SessionReport{
		SessionId: "sess-1",
		Game:      "doom",
		Reason:    "exit",
		Files:     []*pb.ReportFile{{Name: "run.log", Tail: []byte("boom")}},
	})
	require.NoError(t, err)

	listResp, err = adminAPI.ListSessionReports(ctx, &pbadmin.ListSessionReportsRequest{})
	require.NoError(t, err)
	require.Len(t, listResp.GetReports(), 1)

	getResp, err := adminAPI.GetSessionReport(ctx, &pbadmin.GetSessionReportRequest{Id: listResp.GetReports()[0].GetId()})
	require.NoError(t, err)
	assert.Equal(t, "sess-1", getResp.GetEntry().GetSessionId())
	require.Len(t, getResp.GetFiles(), 1)
	assert.Equal(t, []byte("boom"), getResp.GetFiles()[0].GetTail())

	_, err = adminAPI.GetSessionReport(ctx, &pbadmin.GetSessionReportRequest{Id: "missing"})
	assert.Equal(t, codes.NotFound, status.Code(err))
}

//nolint:paralleltest // shares test Redis DB
func TestMyStatsAndCurrentPlayAndEndPlay(t *testing.T) {
	ctx := context.Background()
	rc := openTestRedis(t, 12)
	stStore := stats.New(rc)
	require.NoError(t, stStore.Record(ctx, stats.Session{
		PlayerID: 1, GameID: "g1", Played: 2 * time.Minute, EndedAt: time.Now(),
	}))

	sessRouter := &stubSessionRouter{byOwner: map[int64]play.SessionInfo{}}
	cmds := stations.NewCommandService(slog.New(slog.DiscardHandler), &ids{}, time.Second, 0)
	sig := stations.NewSignalingService(slog.New(slog.DiscardHandler), time.Minute)
	lc := stations.NewLifecycle(slog.New(slog.DiscardHandler), "hub-1", nil, cmds, sig, nil, nil)

	p := play.NewService(slog.New(slog.DiscardHandler), nil, nil, cmds, lc, sessRouter, nil, players{}, nil).
		WithStats(stStore, nil)
	sigAPI := NewHubSignalingAPI(p, nil, ice.Config{})

	authCtx := withCookies("access_token=good; session_id=s1")

	// MyStats: unauth, internal auth error, success with Last + Badges.
	_, err := sigAPI.MyStats(ctx, &pb.MyStatsRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	pFail := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, failingPlayers{err: errors.New("boom")}, nil)
	sigFail := NewHubSignalingAPI(pFail, nil, ice.Config{})
	_, err = sigFail.MyStats(authCtx, &pb.MyStatsRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	ms, err := sigAPI.MyStats(authCtx, &pb.MyStatsRequest{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), ms.GetSessions())
	require.NotNil(t, ms.GetLast())
	assert.Equal(t, "g1", ms.GetLast().GetGameId())
	assert.Equal(t, (2 * time.Minute).Milliseconds(), ms.GetGamePlayedMs()["g1"])
	assert.NotEmpty(t, ms.GetBadges())

	// CurrentPlay: unauth, internal error, inactive, active.
	_, err = sigAPI.CurrentPlay(ctx, &pb.CurrentPlayRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = sigFail.CurrentPlay(authCtx, &pb.CurrentPlayRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	cp, err := sigAPI.CurrentPlay(authCtx, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.False(t, cp.GetActive())

	sessRouter.byOwner[1] = play.SessionInfo{
		SessionID: "sess-1", OwnerID: 1, GameID: "g1", StationName: "st-1", LoginSession: "s1",
	}
	cp, err = sigAPI.CurrentPlay(authCtx, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.True(t, cp.GetActive())
	assert.Equal(t, "g1", cp.GetGameId())

	// EndPlay: unauth, internal auth error, wrong game -> NotFound, store error, success.
	_, err = sigAPI.EndPlay(ctx, &pb.EndPlayRequest{GameId: "g1"})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = sigFail.EndPlay(authCtx, &pb.EndPlayRequest{GameId: "g1"})
	assert.Equal(t, codes.Internal, status.Code(err))

	_, err = sigAPI.EndPlay(authCtx, &pb.EndPlayRequest{GameId: "other-game"})
	assert.Equal(t, codes.NotFound, status.Code(err))

	sessRouter.err = errors.New("redis down")
	_, err = sigAPI.EndPlay(authCtx, &pb.EndPlayRequest{GameId: "g1"})
	assert.Equal(t, codes.Internal, status.Code(err))
	sessRouter.err = nil

	_, err = sigAPI.EndPlay(authCtx, &pb.EndPlayRequest{GameId: "g1"})
	require.NoError(t, err)
}

func TestLibraryAPI_GameGamesLibraryAndSteamRefresh(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	gameID := "00000000-0000-0000-0000-000000000001"
	missingGameID := "00000000-0000-0000-0000-000000000002"
	cat := &stubCatalog{games: []library.Game{{ID: gameID, Name: "Doom", SteamAppID: 42, TimeToBeat: library.TimeToBeat{Main: 3600, Extras: 7200, Complete: 14400}}}}
	libSvc := library.NewService(slog.New(slog.DiscardHandler), cat)
	require.NoError(t, libSvc.SetStationGames(ctx, "st-1", []library.StationGame{{GameID: gameID}}, false))

	// Non-steam mode: RefreshSteamLibrary returns FailedPrecondition; Game & GamesLibrary work.
	pNorm := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	api := NewHubAPI(pNorm, libSvc).(*hubGameAPI)
	api.Register(grpc.NewServer())

	authCtx := withCookies("access_token=good; session_id=s")
	_, err := api.RefreshSteamLibrary(ctx, &pb.RefreshSteamLibraryRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = api.RefreshSteamLibrary(authCtx, &pb.RefreshSteamLibraryRequest{})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	pFail := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, failingPlayers{err: errors.New("down")}, nil)
	apiFail := NewHubAPI(pFail, libSvc).(*hubGameAPI)
	_, err = apiFail.RefreshSteamLibrary(authCtx, &pb.RefreshSteamLibraryRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = apiFail.Game(authCtx, &pb.GameRequest{Id: gameID})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Game validation, not found, internal, success.
	_, err = api.Game(authCtx, &pb.GameRequest{Id: ""})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.Game(authCtx, &pb.GameRequest{Id: missingGameID})
	assert.Equal(t, codes.NotFound, status.Code(err))

	cat.err = errors.New("db down")
	_, err = api.Game(authCtx, &pb.GameRequest{Id: gameID})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.GamesLibrary(authCtx, &pb.GamesLibraryRequest{})
	require.Error(t, err)
	cat.err = nil

	gResp, err := api.Game(authCtx, &pb.GameRequest{Id: gameID})
	require.NoError(t, err)
	assert.Equal(t, "Doom", gResp.GetGame().GetName())
	assert.EqualValues(t, 3600, gResp.GetGame().GetTimeToBeat().GetMainSeconds())
	assert.EqualValues(t, 7200, gResp.GetGame().GetTimeToBeat().GetExtrasSeconds())
	assert.EqualValues(t, 14400, gResp.GetGame().GetTimeToBeat().GetCompleteSeconds())

	glResp, err := api.GamesLibrary(authCtx, &pb.GamesLibraryRequest{})
	require.NoError(t, err)
	require.Len(t, glResp.GetGames(), 1)

	// Steam mode: PlayerSteamLibrary success and error.
	steamStub := &stubSteamLib{lib: steam.Library{
		Visible:   true,
		AppIDs:    []uint32{42},
		Activity:  map[uint32]steam.GameActivity{42: {PlayedMinutes: 90, LastPlayedAt: 1734500000}, 99: {PlayedMinutes: 3}},
		FetchedAt: time.Now(),
	}}
	ach := &stubAchievements{}
	steamVerifier := steamPlayers{}
	pSteam := play.NewService(slog.New(slog.DiscardHandler), libSvc, nil, nil, nil, nil, nil, steamVerifier, nil).
		WithMode(play.ModeSteam).
		WithSteamLibraries(steamStub).WithSteamAchievements(ach)
	apiSteam := NewHubAPI(pSteam, libSvc).(*hubGameAPI)

	stLib, err := apiSteam.RefreshSteamLibrary(authCtx, &pb.RefreshSteamLibraryRequest{})
	require.NoError(t, err)
	assert.Equal(t, []string{gameID}, stLib.GetOwnedGameIds())
	require.Contains(t, stLib.GetPlaytime(), gameID)
	assert.Equal(t, (90 * time.Minute).Milliseconds(), stLib.GetPlaytime()[gameID].GetPlayedMs())
	assert.Equal(t, int64(1734500000_000), stLib.GetPlaytime()[gameID].GetLastPlayedAtMs())

	gResp, err = apiSteam.Game(authCtx, &pb.GameRequest{Id: gameID})
	require.NoError(t, err)
	assert.NotNil(t, gResp.GetSteam())
	assert.True(t, gResp.GetSteam().GetAchievementsSupported())
	require.Len(t, gResp.GetSteam().GetPlaytime(), 1)
	assert.Equal(t, (90 * time.Minute).Milliseconds(), gResp.GetSteam().GetPlaytime()[gameID].GetPlayedMs())
	assert.Nil(t, gResp.GetAchievements())
	assert.Zero(t, ach.calls)

	req := &pb.GameRequest{Id: gameID, IncludeAchievements: true}
	gResp, err = apiSteam.Game(authCtx, req)
	require.NoError(t, err)
	assert.Equal(t, 1, ach.calls)
	assert.EqualValues(t, 76561198000000000, ach.steamID)
	assert.EqualValues(t, 42, ach.appID)
	assert.EqualValues(t, 10, gResp.GetAchievements().GetTotal())
	assert.EqualValues(t, 2, gResp.GetAchievements().GetUnlocked())
	require.Len(t, gResp.GetAchievements().GetItems(), 1)
	assert.Equal(t, "Explorer", gResp.GetAchievements().GetItems()[0].GetName())
	assert.EqualValues(t, 99, gResp.GetAchievements().GetItems()[0].GetUnlockedAt())
	assert.Equal(t, "https://x/i.jpg", gResp.GetAchievements().GetItems()[0].GetIcon())
	assert.Nil(t, gResp.GetAchievements().GetItems()[0].Rarity)

	ach.err = errors.New("private stats")
	gResp, err = apiSteam.Game(authCtx, req)
	require.NoError(t, err)
	assert.Nil(t, gResp.GetAchievements())
	assert.Equal(t, "Doom", gResp.GetGame().GetName())
	assert.Equal(t, 2, ach.calls)
	ach.err = nil

	steamStub.lib.Visible = false
	gResp, err = apiSteam.Game(authCtx, req)
	require.NoError(t, err)
	assert.False(t, gResp.GetSteam().GetAchievementsSupported())
	assert.Empty(t, gResp.GetSteam().GetPlaytime())
	assert.Nil(t, gResp.GetAchievements())

	steamStub.lib.Visible = true
	steamStub.lib.AppIDs = nil
	gResp, err = apiSteam.Game(authCtx, req)
	require.NoError(t, err)
	assert.Empty(t, gResp.GetSteam().GetPlaytime())
	assert.Nil(t, gResp.GetAchievements())
	assert.Equal(t, 2, ach.calls)

	steamStub.lib.AppIDs = []uint32{42}

	steamStub.err = errors.New("steam down")
	gResp, err = apiSteam.Game(authCtx, &pb.GameRequest{Id: gameID})
	require.NoError(t, err)
	assert.True(t, gResp.GetSteam().GetUnavailable())

	glResp, err = apiSteam.GamesLibrary(authCtx, &pb.GamesLibraryRequest{})
	require.NoError(t, err)
	assert.True(t, glResp.GetSteam().GetUnavailable())

	steamStub.err = nil

	cat.err = errors.New("catalog down")
	_, err = apiSteam.RefreshSteamLibrary(authCtx, &pb.RefreshSteamLibraryRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
}
