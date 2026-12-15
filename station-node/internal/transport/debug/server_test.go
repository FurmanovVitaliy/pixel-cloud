package debug

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakes of the three services the debug API talks to.

type fakeMonitoring struct{ load monitoring.SystemLoad }

func (f *fakeMonitoring) GetCurrentLoad() monitoring.SystemLoad { return f.load }
func (f *fakeMonitoring) GetAverageLoad() monitoring.SystemLoad { return f.load }
func (f *fakeMonitoring) ResetAndRecalculate(context.Context)   {}

var _ Load = (*fakeMonitoring)(nil)

type fakeScanner struct {
	games     []library.Game
	hash      string
	err       error
	rescanErr error
}

func (f *fakeScanner) GetGames(context.Context) ([]library.Game, string, error) {
	return f.games, f.hash, f.err
}
func (f *fakeScanner) CheckForChanges(context.Context, string) (bool, error) { return false, nil }
func (f *fakeScanner) ForceRescan(context.Context) error                     { return f.rescanErr }
func (f *fakeScanner) SetMode(context.Context, mode.Mode) error              { return nil }

var _ Library = (*fakeScanner)(nil)

type fakeSession struct {
	sessions []sessions.Session
	slots    int
	create   func(context.Context, sessions.CreateParams) (*sessions.Session, error)
	stop     func(context.Context, string) error
	stream   func(context.Context, string, streaming.SignalSink) error
	signal   func(streaming.Signal) error
	// created is what the last CreateSession gave; Launch starts it.
	created *sessions.Session
}

func (f *fakeSession) CreateSession(ctx context.Context, p sessions.CreateParams) (*sessions.Session, error) {
	created, err := f.create(ctx, p)
	f.created = created

	return created, err
}

func (f *fakeSession) Launch(context.Context, string, *saves.Keys, sessions.SteamSignIn) (*sessions.Session, error) {
	return f.created, nil
}
func (f *fakeSession) StopSession(ctx context.Context, id string) error { return f.stop(ctx, id) }
func (f *fakeSession) StartStreaming(ctx context.Context, id string, sink streaming.SignalSink) error {
	return f.stream(ctx, id, sink)
}
func (f *fakeSession) PauseSession(context.Context, string) error { return nil }
func (f *fakeSession) HandleSignal(signal streaming.Signal) error { return f.signal(signal) }
func (f *fakeSession) List() []sessions.Session                   { return f.sessions }
func (f *fakeSession) AvailableSlots() int                        { return f.slots }
func (f *fakeSession) OnSessionEnded(func(string))                {}
func (f *fakeSession) SetMode(mode.Mode)                          {}
func (f *fakeSession) Health() sessions.Health                    { return sessions.Health{} }

var _ Sessions = (*fakeSession)(nil)

func newTestServer(t *testing.T, deps *Dependencies) *httptest.Server {
	t.Helper()

	s := NewDebugServer(&Config{Enabled: true, Port: "8080"}, deps, slog.New(slog.DiscardHandler))
	require.NotNil(t, s)

	return httptest.NewServer(s.server.Handler)
}

func depsOf(mon *fakeMonitoring, scan *fakeScanner, ses *fakeSession) *Dependencies {
	return &Dependencies{MonitoringService: mon, ScannerService: scan, SessionService: ses}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()

	data, err := json.Marshal(v)
	require.NoError(t, err)

	return string(data)
}

// The debug API runs sessions without the hub: only this machine reaches it, whatever allowed_ips
// says.
func TestNewDebugServer_ListensOnLoopbackOnly(t *testing.T) {
	t.Parallel()

	for _, allowed := range [][]string{nil, {"0.0.0.0"}} {
		s := NewDebugServer(&Config{Enabled: true, Port: "28080", AllowedIPs: allowed}, &Dependencies{}, slog.New(slog.DiscardHandler))
		assert.Equal(t, "127.0.0.1:28080", s.server.Addr)
	}
}

func TestNewDebugServer_DisabledIsNil(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)
	assert.Nil(t, NewDebugServer(&Config{Enabled: false}, nil, log))
	assert.Nil(t, NewDebugServer(nil, nil, log))
}

func TestHealth(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodGet, "/debug/health", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var health HealthResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &health))
	assert.Equal(t, "healthy", health.Status)
	assert.NotEmpty(t, health.Uptime)

	w = do(t, srv, http.MethodPost, "/debug/health", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestMonitoringCurrent(t *testing.T) {
	t.Parallel()

	load := monitoring.SystemLoad{CPU: 12.5, RAM: 30, GPU: 40, NET: 50}

	srv := newTestServer(t, depsOf(&fakeMonitoring{load: load}, &fakeScanner{}, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodGet, "/debug/monitoring/current", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var got MonitoringCurrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.InEpsilon(t, 12.5, got.CPU, 0.001)
	assert.InEpsilon(t, 30, got.RAM, 0.001)
	assert.InEpsilon(t, 40, got.GPU, 0.001)
	assert.InEpsilon(t, 50, got.Network, 0.001)

	w = do(t, srv, http.MethodPost, "/debug/monitoring/current", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestScannerGames(t *testing.T) {
	t.Parallel()

	scan := &fakeScanner{
		games: []library.Game{{ID: "1", Name: "a"}, {ID: "2", Name: "b"}},
		hash:  "abc",
	}

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, scan, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodGet, "/debug/scanner/games", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var got ScannerGamesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "abc", got.Hash)
	assert.Equal(t, 2, got.Count)
	require.Len(t, got.Games, 2)
	assert.Equal(t, "b", got.Games[1].Name)

	scan.err = errors.New("scanner down")
	w = do(t, srv, http.MethodGet, "/debug/scanner/games", nil)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestScannerHash(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{hash: "abc"}, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodGet, "/debug/scanner/hash", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var got SuccessResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.Success)
	assert.Equal(t, "abc", got.Data.(map[string]any)["hash"])
}

func TestScannerTrigger(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodPost, "/debug/scanner/trigger", map[string]any{"force": true})
	require.Equal(t, http.StatusOK, w.Code)

	var got SuccessResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.Success)

	w = do(t, srv, http.MethodGet, "/debug/scanner/trigger", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestScannerTrigger_RescanError(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{rescanErr: errors.New("no")}, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodPost, "/debug/scanner/trigger", map[string]any{"force": true})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSessionCreate(t *testing.T) {
	t.Parallel()

	created := &sessions.Session{ID: "s1", Username: "alice", GameID: "g1", GameName: "game"}
	ses := &fakeSession{
		create: func(_ context.Context, p sessions.CreateParams) (*sessions.Session, error) {
			assert.Equal(t, "s1", p.SessionID)
			assert.Equal(t, "alice", p.Username)

			return created, nil
		},
	}

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, ses))
	defer srv.Close()

	w := do(t, srv, http.MethodPost, "/debug/session/create", SessionCreateRequest{SessionID: "s1", Username: "alice", GameID: "g1"})
	require.Equal(t, http.StatusOK, w.Code)

	var got SuccessResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	info := got.Data.(map[string]any)
	assert.Equal(t, "s1", info["session_id"])
	assert.Equal(t, "alice", info["username"])
	assert.Equal(t, "g1", info["game_id"])

	w = do(t, srv, http.MethodPost, "/debug/session/create", "{bad json")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	ses.create = func(context.Context, sessions.CreateParams) (*sessions.Session, error) {
		return nil, errors.New("no slots")
	}
	w = do(t, srv, http.MethodPost, "/debug/session/create", SessionCreateRequest{SessionID: "s2", Username: "bob"})
	assert.Equal(t, http.StatusInternalServerError, w.Code)

	w = do(t, srv, http.MethodGet, "/debug/session/create", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestSessionStop(t *testing.T) {
	t.Parallel()

	var stopped string

	ses := &fakeSession{stop: func(_ context.Context, id string) error {
		stopped = id
		return nil
	}}

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, ses))
	defer srv.Close()

	w := do(t, srv, http.MethodPost, "/debug/session/stop", SessionStopRequest{SessionID: "s1"})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "s1", stopped)

	w = do(t, srv, http.MethodPost, "/debug/session/stop", "{bad")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	ses.stop = func(context.Context, string) error { return errors.New("no session") }
	w = do(t, srv, http.MethodPost, "/debug/session/stop", SessionStopRequest{SessionID: "nope"})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSessionList(t *testing.T) {
	t.Parallel()

	ses := &fakeSession{
		sessions: []sessions.Session{{ID: "s1", Username: "alice", GameID: "g1", VideoPort: 1000, AudioPort: 1001}},
		slots:    3,
	}

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, ses))
	defer srv.Close()

	w := do(t, srv, http.MethodGet, "/debug/session/list", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var got SessionListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, 3, got.AvailableSlots)
	require.Len(t, got.Sessions, 1)
	assert.Equal(t, "s1", got.Sessions[0].SessionID)
	assert.Equal(t, 1000, got.Sessions[0].VideoPort)
	assert.Equal(t, 1001, got.Sessions[0].AudioPort)
}

func TestSessionStream(t *testing.T) {
	t.Parallel()

	ses := &fakeSession{
		stream: func(_ context.Context, id string, sink streaming.SignalSink) error {
			assert.Equal(t, "s1", id)
			sink.SendSignal(streaming.Signal{SessionID: "s1", Type: streaming.SignalOffer, SDP: "v=0"})
			sink.SendSignal(streaming.Signal{SessionID: "s1", Type: streaming.SignalCandidate, Candidate: "c1", SDPMid: "0", SDPMLineIndex: 1})
			sink.SendSignal(streaming.Signal{SessionID: "s1", Type: streaming.SignalCandidate, Candidate: "c2", SDPMid: "0", SDPMLineIndex: 2})
			sink.SendSignal(streaming.Signal{SessionID: "s1", Type: streaming.SignalGatheringComplete})

			return nil
		},
	}

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, ses))
	defer srv.Close()

	w := do(t, srv, http.MethodPost, "/debug/session/stream", SessionStreamRequest{SessionID: "s1"})
	require.Equal(t, http.StatusOK, w.Code)

	var got SessionStreamResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "offer", got.Offer.Type)
	assert.Equal(t, "v=0", got.Offer.SDP)
	require.Len(t, got.Candidates, 2)
	assert.Equal(t, "c1", got.Candidates[0].Candidate)
	assert.Equal(t, uint16(2), got.Candidates[1].SDPMLineIndex)

	ses.stream = func(context.Context, string, streaming.SignalSink) error {
		return errors.New("no session")
	}
	w = do(t, srv, http.MethodPost, "/debug/session/stream", SessionStreamRequest{SessionID: "nope"})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSessionAnswer(t *testing.T) {
	t.Parallel()

	var gotSignal streaming.Signal

	ses := &fakeSession{signal: func(s streaming.Signal) error {
		gotSignal = s
		return nil
	}}

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, ses))
	defer srv.Close()

	w := do(t, srv, http.MethodPost, "/debug/session/answer", SessionAnswerRequest{SessionID: "s1", SDP: "answer-sdp"})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, streaming.SignalAnswer, gotSignal.Type)
	assert.Equal(t, "s1", gotSignal.SessionID)
	assert.Equal(t, "answer-sdp", gotSignal.SDP)

	ses.signal = func(streaming.Signal) error { return errors.New("no peer") }
	w = do(t, srv, http.MethodPost, "/debug/session/answer", SessionAnswerRequest{SessionID: "s1", SDP: "x"})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSessionPlayer_ServesThePage(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, depsOf(&fakeMonitoring{}, &fakeScanner{}, &fakeSession{}))
	defer srv.Close()

	w := do(t, srv, http.MethodGet, "/debug/session/player", nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "<html")

	w = do(t, srv, http.MethodPost, "/debug/session/player", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestRecoveryMiddleware_TurnsAPanicInto500(t *testing.T) {
	t.Parallel()

	s := NewDebugServer(&Config{Enabled: true}, nil, slog.New(slog.DiscardHandler))
	require.NotNil(t, s)
	handler := s.recoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/debug/health", http.NoBody))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestIPRestrictionMiddleware(t *testing.T) {
	t.Parallel()

	newServer := func(allowed []string) *Server {
		s := NewDebugServer(&Config{Enabled: true, AllowedIPs: allowed}, nil, slog.New(slog.DiscardHandler))
		require.NotNil(t, s)

		return s
	}
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	w := httptest.NewRecorder()
	newServer([]string{"192.0.2.1"}).ipRestrictionMiddleware(inner).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	assert.Equal(t, http.StatusOK, w.Code, "the listed IP is allowed")

	w = httptest.NewRecorder()
	newServer([]string{"10.0.0.1"}).ipRestrictionMiddleware(inner).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	assert.Equal(t, http.StatusForbidden, w.Code, "another IP is refused")

	// localhost is allowed only when the list names it.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	req.RemoteAddr = "127.0.0.1:1234"
	w = httptest.NewRecorder()
	newServer([]string{"127.0.0.1"}).ipRestrictionMiddleware(inner).ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	w = httptest.NewRecorder()
	newServer([]string{"10.0.0.1"}).ipRestrictionMiddleware(inner).ServeHTTP(w, req)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestLoggingMiddleware_CapturesTheStatus(t *testing.T) {
	t.Parallel()

	s := NewDebugServer(&Config{Enabled: true}, nil, slog.New(slog.DiscardHandler))
	require.NotNil(t, s)
	handler := s.loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/debug/health", http.NoBody))
	assert.Equal(t, http.StatusTeapot, w.Code)
}

// do sends one request to the test server and returns the recorded answer.
func do(t *testing.T, srv *httptest.Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body == nil {
		reader = http.NoBody
	} else if s, ok := body.(string); ok {
		reader = strings.NewReader(s)
	} else {
		reader = strings.NewReader(mustJSON(t, body))
	}

	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, reader)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(w, req)

	return w
}
