package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	pbPlayer "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeShowcase answers with what the test sets and records the calls.
type fakeShowcase struct {
	mu          sync.Mutex
	bindErr     error
	connectErr  error
	endErr      error
	address     string
	env         showcase.PlayerEnv
	connected   []string
	left        chan string
	ended       []string
	entries     []showcase.Entry
	boundExpiry time.Time
}

func (f *fakeShowcase) Catalog() []showcase.Entry      { return f.entries }
func (f *fakeShowcase) SessionDuration() time.Duration { return 5 * time.Minute }

func (f *fakeShowcase) Bind(_ context.Context, address, _ string, env showcase.PlayerEnv) (showcase.Bound, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.address, f.env = address, env
	if f.bindErr != nil {
		return showcase.Bound{}, f.bindErr
	}

	return showcase.Bound{SessionID: "s1", Token: "tok", ExpiresAt: f.boundExpiry}, nil
}

func (f *fakeShowcase) Connect(_ context.Context, sessionID, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.connected = append(f.connected, sessionID+"/"+token)

	return f.connectErr
}

func (f *fakeShowcase) Disconnect(_ context.Context, sessionID string) { f.left <- sessionID }

func (f *fakeShowcase) End(_ context.Context, sessionID, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.ended = append(f.ended, sessionID+"/"+token)

	return f.endErr
}

// fakeSignaling is the station's side: what the visitor sends lands in toStation, and the test
// writes the station's messages to the session's channel.
type fakeSignaling struct {
	mu        sync.Mutex
	clients   map[string]chan *pbWebRTC.WrtcSignalingMessage
	toStation chan *pbWebRTC.WrtcSignalingMessage
	sendErr   error
}

func newFakeSignaling() *fakeSignaling {
	return &fakeSignaling{clients: map[string]chan *pbWebRTC.WrtcSignalingMessage{}, toStation: make(chan *pbWebRTC.WrtcSignalingMessage, 16)}
}

func (f *fakeSignaling) Attach(id string) (<-chan *pbWebRTC.WrtcSignalingMessage, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.clients[id]; ok {
		return nil, false
	}

	ch := make(chan *pbWebRTC.WrtcSignalingMessage, 16)
	f.clients[id] = ch

	return ch, true
}

func (f *fakeSignaling) Detach(id string, _ <-chan *pbWebRTC.WrtcSignalingMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.clients, id)
}

func (f *fakeSignaling) client(id string) chan *pbWebRTC.WrtcSignalingMessage {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.clients[id]
}

func (f *fakeSignaling) ToStation(_ context.Context, msg *pbWebRTC.WrtcSignalingMessage) error {
	if f.sendErr != nil {
		return f.sendErr
	}

	f.toStation <- msg

	return nil
}

const origin = "https://play.example.com"

func newServer(t *testing.T, sc *fakeShowcase, sig *fakeSignaling, opts Options) *httptest.Server {
	t.Helper()

	if sc.left == nil {
		sc.left = make(chan string, 4)
	}

	if opts.KeepAlive.PongWait == 0 {
		opts.KeepAlive = KeepAlive{PongWait: time.Second, PingPeriod: 20 * time.Millisecond, WriteWait: time.Second}
	}

	if opts.MessagesPerSecond == 0 {
		opts.MessagesPerSecond, opts.MessageBurst = 100, 100
	}

	srv := httptest.NewServer(New(slog.New(slog.DiscardHandler), sc, sig, opts).Routes())
	t.Cleanup(srv.Close)

	return srv
}

// reply is what a test reads of a response, its body read and closed.
type reply struct {
	StatusCode int
	Header     http.Header
}

func post(t *testing.T, url, body string, header http.Header) (reply, map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(body))
	require.NoError(t, err)

	maps.Copy(req.Header, header)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	var out map[string]any

	_ = json.NewDecoder(resp.Body).Decode(&out)

	return reply{resp.StatusCode, resp.Header}, out
}

func get(t *testing.T, url string) (reply, []byte) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	var buf bytes.Buffer

	_, _ = buf.ReadFrom(resp.Body)

	return reply{resp.StatusCode, resp.Header}, buf.Bytes()
}

func TestCatalogAndIceServers(t *testing.T) {
	t.Parallel()

	sc := &fakeShowcase{entries: []showcase.Entry{{
		Game: showcase.Game{ID: "g1", Name: "freedoom"},
		Card: showcase.Card{Name: "Freedoom", Poster: "/demo-media/p.svg", Genres: []string{"Shooter"}, ReleaseDate: 2024},
	}}}
	srv := newServer(t, sc, newFakeSignaling(), Options{StunURLs: []string{"stun:stun.example.com:3478"}})

	resp, body := get(t, srv.URL+"/demo/api/catalog")
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	assert.JSONEq(t, `{"sessionSeconds":300,"games":[{"id":"g1","name":"Freedoom","url":"","posterUrl":"/demo-media/p.svg",
		"platform":"Linux","rating":0,"summary":"","trailers":[],"screenshots":[],"genres":["Shooter"],"releaseDate":2024,
		"ageRating":"","publisher":"","developer":""}]}`, string(body))

	_, body = get(t, srv.URL+"/demo/api/ice-servers")
	assert.JSONEq(t, `{"iceServers":[{"urls":["stun:stun.example.com:3478"]}]}`, string(body))

	resp, _ = get(t, srv.URL+"/healthz")
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Without STUN servers the list is empty, not null.
	_, body = get(t, newServer(t, &fakeShowcase{}, newFakeSignaling(), Options{}).URL+"/demo/api/ice-servers")
	assert.JSONEq(t, `{"iceServers":[]}`, string(body))
}

func TestPlay(t *testing.T) {
	t.Parallel()

	sc := &fakeShowcase{boundExpiry: time.UnixMilli(1_800_000_000_000)}
	srv := newServer(t, sc, newFakeSignaling(), Options{Origin: origin, BehindProxy: true})

	resp, out := post(t, srv.URL+"/demo/api/play",
		`{"gameId":"g1","playerEnv":{"platform":"PLATFORM_WEB","displayWidth":1280,"displayHeight":720,"inputType":"INPUT_KEYBOARD","inputVendor":"v","inputProduct":"p"}}`,
		http.Header{"Origin": {origin}, "X-Forwarded-For": {"203.0.113.5, 10.0.0.1"}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, map[string]any{"sessionId": "s1", "demoToken": "tok", "expiresAtMs": float64(1_800_000_000_000)}, out)
	assert.Equal(t, "203.0.113.5", sc.address, "the proxy's address of the visitor, from loopback")
	assert.Equal(t, showcase.PlayerEnv{
		Platform: int32(pbPlayer.Platform_PLATFORM_WEB), InputType: int32(pbPlayer.Input_INPUT_KEYBOARD),
		DisplayWidth: 1280, DisplayHeight: 720, InputVendor: "v", InputProduct: "p",
	}, sc.env)

	resp, out = post(t, srv.URL+"/demo/api/play", `{}`, http.Header{"Origin": {"https://evil.example"}})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, "DEMO-007", out["service_code"])

	resp, out = post(t, srv.URL+"/demo/api/play", `{`, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "DEMO-000", out["service_code"])

	resp, _ = post(t, srv.URL+"/demo/api/play", `{"gameId":"`+strings.Repeat("a", maxBody)+`"}`, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "a body past the limit")
}

func TestPlay_Refusals(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{showcase.ErrNoStation, http.StatusServiceUnavailable, "DEMO-001"},
		{showcase.ErrBusy, http.StatusConflict, "DEMO-002"},
		{showcase.ErrUnknownGame, http.StatusNotFound, "DEMO-003"},
		{&showcase.TooManyPlaysError{RetryAfter: 1500 * time.Millisecond}, http.StatusTooManyRequests, "DEMO-004"},
		{errors.Join(showcase.ErrStation, errors.New("refused")), http.StatusServiceUnavailable, "DEMO-005"},
		{showcase.ErrNotFound, http.StatusNotFound, "DEMO-006"},
	} {
		srv := newServer(t, &fakeShowcase{bindErr: tc.err}, newFakeSignaling(), Options{})

		resp, out := post(t, srv.URL+"/demo/api/play", `{"gameId":"g1"}`, nil)
		assert.Equal(t, tc.status, resp.StatusCode, tc.code)
		assert.Equal(t, tc.code, out["service_code"])

		if tc.code == "DEMO-004" {
			assert.Equal(t, "2", resp.Header.Get("Retry-After"))
		}
	}
}

func TestEnd(t *testing.T) {
	t.Parallel()

	sc := &fakeShowcase{}
	srv := newServer(t, sc, newFakeSignaling(), Options{Origin: origin})

	resp, out := post(t, srv.URL+"/demo/api/end", `{"sessionId":"s1","demoToken":"tok"}`, http.Header{"Origin": {origin}})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, out)
	assert.Equal(t, []string{"s1/tok"}, sc.ended)

	resp, _ = post(t, srv.URL+"/demo/api/end", `{}`, http.Header{"Origin": {"https://evil.example"}})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	resp, _ = post(t, srv.URL+"/demo/api/end", `[`, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	sc.endErr = showcase.ErrNotFound
	resp, out = post(t, srv.URL+"/demo/api/end", `{"sessionId":"s1","demoToken":"bad"}`, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "DEMO-006", out["service_code"])
}

func TestClientAddress(t *testing.T) {
	t.Parallel()

	h := New(slog.New(slog.DiscardHandler), &fakeShowcase{}, newFakeSignaling(), Options{BehindProxy: true})
	direct := New(slog.New(slog.DiscardHandler), &fakeShowcase{}, newFakeSignaling(), Options{})

	req := func(remote, forwarded string) *http.Request {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", nil)
		r.RemoteAddr = remote

		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}

		return r
	}

	assert.Equal(t, "203.0.113.5", h.clientAddress(req("127.0.0.1:5000", "203.0.113.5")))
	assert.Equal(t, "2001:db8:1:2::/64", h.clientAddress(req("[::1]:5000", "2001:db8:1:2:3:4:5:6")), "an IPv6 /64")
	assert.Equal(t, "127.0.0.1", h.clientAddress(req("127.0.0.1:5000", "garbage")))
	assert.Equal(t, "198.51.100.7", h.clientAddress(req("198.51.100.7:5000", "203.0.113.5")), "a forwarded address from elsewhere is not taken")
	assert.Equal(t, "127.0.0.1", direct.clientAddress(req("127.0.0.1:5000", "203.0.113.5")), "not behind the proxy")
	assert.Equal(t, "203.0.113.5", direct.clientAddress(req("[::ffff:203.0.113.5]:5000", "")), "a mapped IPv4 address")
	assert.Equal(t, "pipe", direct.clientAddress(req("pipe", "")))
}

// dial opens the visitor's signaling with token.
func dial(t *testing.T, srv *httptest.Server, token string, header http.Header) (*websocket.Conn, reply, error) {
	t.Helper()

	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/demo/api/signaling?token=" + token

	conn, resp, err := websocket.DefaultDialer.Dial(url, header)

	var r reply
	if resp != nil {
		r = reply{resp.StatusCode, resp.Header}
		_ = resp.Body.Close()
	}

	if conn != nil {
		t.Cleanup(func() { _ = conn.Close() })
	}

	return conn, r, err
}

// closeCode reads until the server closes and returns its code.
func closeCode(t *testing.T, conn *websocket.Conn) int {
	t.Helper()

	for {
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}

		if ce, ok := errors.AsType[*websocket.CloseError](err); ok {
			return ce.Code
		}

		return -1
	}
}

// The visitor's messages go to the station under their session, the station's come back, and
// the session's end closes the connection with session_not_found.
func TestSignaling_Relay(t *testing.T) {
	t.Parallel()

	sc := &fakeShowcase{}
	sig := newFakeSignaling()
	srv := newServer(t, sc, sig, Options{Origin: origin})

	conn, _, err := dial(t, srv, "tok", http.Header{"Origin": {origin}})
	require.NoError(t, err)

	// The page's handshake names the session as an answer with no SDP: it is not the station's.
	require.NoError(t, conn.WriteJSON(map[string]any{"session_id": "s1", "message_type": "answer"}))
	require.Eventually(t, func() bool { return sig.client("s1") != nil }, time.Second, time.Millisecond)

	require.NoError(t, conn.WriteJSON(map[string]any{
		"session_id": "someone-else", "message_type": "answer",
		"session_description": map[string]any{"sdp": "v=0", "type": "answer"},
	}))

	got := <-sig.toStation
	assert.Equal(t, "s1", got.GetSessionId(), "always the visitor's own session")
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER, got.GetMessageType())
	assert.Equal(t, "v=0", got.GetSessionDescription().GetSdp())

	require.NoError(t, conn.WriteJSON(map[string]any{
		"message_type": "MESSAGE_TYPE_CANDIDATE", "ice_candidate": map[string]any{"candidate": "candidate:1", "sdp_mid": "0", "sdp_mline_index": 1},
	}))

	got = <-sig.toStation
	assert.Equal(t, "candidate:1", got.GetIceCandidate().GetCandidate())
	assert.Equal(t, int32(1), got.GetIceCandidate().GetSdpMlineIndex())

	station := sig.client("s1")
	station <- &pbWebRTC.WrtcSignalingMessage{
		SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "v=0", Type: "offer"}},
	}

	station <- &pbWebRTC.WrtcSignalingMessage{
		SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE,
		Payload: &pbWebRTC.WrtcSignalingMessage_IceCandidate{IceCandidate: &pbWebRTC.IceCandidate{Candidate: "c2", SdpMid: "0"}},
	}

	var offer, cand map[string]any
	require.NoError(t, conn.ReadJSON(&offer))
	require.NoError(t, conn.ReadJSON(&cand))
	assert.Equal(t, "MESSAGE_TYPE_OFFER", offer["message_type"])
	assert.Equal(t, map[string]any{"sdp": "v=0", "type": "offer"}, offer["session_description"])
	assert.Equal(t, "c2", cand["ice_candidate"].(map[string]any)["candidate"])

	close(station) // the session ended
	assert.Equal(t, closeSessionNotFound, closeCode(t, conn))
	assert.Equal(t, "s1", <-sc.left)
	assert.Equal(t, []string{"s1/tok"}, sc.connected)
}

func TestSignaling_Refusals(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		connectErr error
		first      any
		code       int
	}{
		{"no session", nil, map[string]any{}, closeBadRequest},
		{"not json", nil, "nope", closeBadRequest},
		{"wrong token", showcase.ErrNotFound, map[string]any{"session_id": "s1"}, closeSessionNotFound},
		{"another tab", showcase.ErrAttached, map[string]any{"session_id": "s1"}, closeSessionBusy},
		{"station failed", showcase.ErrStation, map[string]any{"session_id": "s1"}, closeStationUnavailable},
		{"no station", showcase.ErrNoStation, map[string]any{"session_id": "s1"}, closeStationUnavailable},
		{"unknown type", nil, map[string]any{
			"session_id": "s1", "message_type": "nonsense", "ice_candidate": map[string]any{"candidate": "y"},
		}, closeBadRequest},
		{"two payloads", nil, map[string]any{
			"session_id": "s1", "message_type": "offer",
			"session_description": map[string]any{"sdp": "x"}, "ice_candidate": map[string]any{"candidate": "y"},
		}, closeBadRequest},
		{"wrong field type", nil, map[string]any{"session_id": 5}, closeBadRequest},
	} {
		srv := newServer(t, &fakeShowcase{connectErr: tc.connectErr}, newFakeSignaling(), Options{})

		conn, _, err := dial(t, srv, "tok", nil)
		require.NoError(t, err, tc.name)

		if s, ok := tc.first.(string); ok {
			require.NoError(t, conn.WriteMessage(websocket.TextMessage, []byte(s)))
		} else {
			require.NoError(t, conn.WriteJSON(tc.first))
		}

		assert.Equal(t, tc.code, closeCode(t, conn), tc.name)
	}
}

func TestSignaling_Limits(t *testing.T) {
	t.Parallel()

	// Another site's page is refused at the upgrade.
	srv := newServer(t, &fakeShowcase{}, newFakeSignaling(), Options{Origin: origin})
	_, resp, err := dial(t, srv, "tok", http.Header{"Origin": {"https://evil.example"}})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// A second connection to a session that has one.
	sig := newFakeSignaling()
	_, _ = sig.Attach("s1")
	conn, _, err := dial(t, newServer(t, &fakeShowcase{}, sig, Options{}), "tok", nil)
	require.NoError(t, err)
	require.NoError(t, conn.WriteJSON(map[string]any{"session_id": "s1"}))
	assert.Equal(t, closeSessionBusy, closeCode(t, conn))

	// Too many messages.
	conn, _, err = dial(t, newServer(t, &fakeShowcase{}, newFakeSignaling(), Options{MessagesPerSecond: 1, MessageBurst: 1}), "tok", nil)
	require.NoError(t, err)

	for range 3 {
		_ = conn.WriteJSON(map[string]any{"session_id": "s1", "message_type": "candidate"})
	}

	assert.Equal(t, websocket.ClosePolicyViolation, closeCode(t, conn))

	// The station's signaling is gone.
	gone := newFakeSignaling()
	gone.sendErr = errors.New("no signaling")
	conn, _, err = dial(t, newServer(t, &fakeShowcase{}, gone, Options{}), "tok", nil)
	require.NoError(t, err)
	require.NoError(t, conn.WriteJSON(map[string]any{"session_id": "s1", "message_type": "answer"}))
	require.NoError(t, conn.WriteJSON(map[string]any{"message_type": "candidate"}))
	assert.Equal(t, closeStationUnavailable, closeCode(t, conn))

	// A visitor who leaves: a normal close, and the session is told.
	sc := &fakeShowcase{}
	conn, _, err = dial(t, newServer(t, sc, newFakeSignaling(), Options{}), "tok", nil)
	require.NoError(t, err)
	require.NoError(t, conn.WriteJSON(map[string]any{"session_id": "s1"}))

	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	time.Sleep(100 * time.Millisecond) // a few pings, answered
	require.NoError(t, conn.Close())
	assert.Equal(t, "s1", <-sc.left)

	// A request that is no WebSocket.
	resp, _ = get(t, srv.URL+"/demo/api/signaling")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	assert.Equal(t, websocket.CloseNormalClosure, func() int { c, _ := closeFor(errors.New("read ws: EOF")); return c }())
}

func TestFromProto_UnknownType(t *testing.T) {
	t.Parallel()

	out := fromProto(&pbWebRTC.WrtcSignalingMessage{MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CLOSE, Error: "bye"})
	assert.Equal(t, &signalDTO{MessageType: "MESSAGE_TYPE_CLOSE", Error: "bye"}, out)
}
