package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// stubHubServer holds every signaling stream open until the gateway ends it.
type stubHubServer struct {
	hub.UnimplementedGatewayHubServer
	ended chan struct{}
	once  sync.Once
}

func (s *stubHubServer) StreamSignalingWebRTC(stream hub.GatewayHub_StreamSignalingWebRTCServer) error {
	<-stream.Context().Done()
	s.once.Do(func() { close(s.ended) })

	return nil
}

func startSignalingGateway(t *testing.T, allowedOrigins []string, ka keepAlive, change ...func(*handler)) (*httptest.Server, *stubHubServer) {
	t.Helper()

	stub := &stubHubServer{ended: make(chan struct{})}

	return startSignalingGatewayWith(t, allowedOrigins, ka, stub, change...), stub
}

func startSignalingGatewayWith(t *testing.T, allowedOrigins []string, ka keepAlive, stub hub.GatewayHubServer, change ...func(*handler)) *httptest.Server {
	t.Helper()

	lis, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer()

	hub.RegisterGatewayHubServer(srv, stub)
	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	h := newHandler(discardLog, nil, conn, allowedOrigins)
	h.keepAlive = ka

	for _, c := range change {
		c(h)
	}

	gw := httptest.NewServer(http.HandlerFunc(h.StartWebRtcSignaling))
	t.Cleanup(gw.Close)

	return gw
}

func wsURL(gw *httptest.Server) string {
	return "ws" + strings.TrimPrefix(gw.URL, "http")
}

func TestStartWebRtcSignaling_ClosesWithBadRequestOnInvalidMessage(t *testing.T) {
	t.Parallel()
	gw, _ := startSignalingGateway(t, nil, defaultKeepAlive)
	ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer ws.Close()

	require.NoError(t, ws.WriteJSON(map[string]string{"session_id": "s", "message_type": "hello"}))

	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _, err = ws.ReadMessage()

	var closeErr *websocket.CloseError
	require.ErrorAs(t, err, &closeErr)
	assert.Equal(t, closeBadRequest, closeErr.Code)
	assert.Equal(t, "bad_request", closeErr.Text)
}

func TestStartWebRtcSignaling_RejectsForeignOrigin(t *testing.T) {
	t.Parallel()
	gw, _ := startSignalingGateway(t, []string{"https://127.0.0.1:3000"}, defaultKeepAlive)

	header := http.Header{"Origin": {"https://evil.example"}}
	_, resp, err := websocket.DefaultDialer.Dial(wsURL(gw), header)
	require.Error(t, err)
	require.NotNil(t, resp)

	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestStartWebRtcSignaling_DropsSilentClient(t *testing.T) {
	t.Parallel()

	ka := defaultKeepAlive
	ka.pongWait, ka.pingPeriod = 300*time.Millisecond, 100*time.Millisecond
	gw, stub := startSignalingGateway(t, nil, ka)
	// The client never reads, so it never answers a ping.
	ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer ws.Close()

	select {
	case <-stub.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the gateway kept the stream of a silent client open")
	}
}

// echoHub sends every message back, as the hub relays the station's answer.
type echoHub struct {
	hub.UnimplementedGatewayHubServer
}

func (echoHub) StreamSignalingWebRTC(stream hub.GatewayHub_StreamSignalingWebRTCServer) error {
	for {
		msg, err := stream.Recv()
		if err != nil {
			return nil //nolint:nilerr // the gateway ended the stream: the echo is over
		}

		if err := stream.Send(msg); err != nil {
			return err
		}
	}
}

// The client's messages reach the hub and the hub's reach the client, as JSON with string types.
func TestStartWebRtcSignaling_RelaysBothWays(t *testing.T) {
	t.Parallel()

	gw := startSignalingGatewayWith(t, nil, defaultKeepAlive, echoHub{})
	ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer ws.Close()

	require.NoError(t, ws.WriteJSON(map[string]any{
		"session_id": "s", "message_type": "candidate",
		"ice_candidate": map[string]any{"candidate": "candidate:1", "sdp_mid": "0", "sdp_mline_index": 0},
	}))

	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))

	var got map[string]any
	require.NoError(t, ws.ReadJSON(&got))
	assert.Equal(t, "MESSAGE_TYPE_CANDIDATE", got["message_type"])
	assert.Equal(t, "s", got["session_id"])
}

// A hub the gateway cannot reach closes the client's WebSocket with 1011 at once.
func TestStartWebRtcSignaling_HubUnreachable(t *testing.T) {
	t.Parallel()

	conn, err := grpc.NewClient("127.0.0.1:1", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	h := newHandler(discardLog, nil, conn, nil)
	gw := httptest.NewServer(http.HandlerFunc(h.StartWebRtcSignaling))
	t.Cleanup(gw.Close)

	ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer ws.Close()

	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _, err = ws.ReadMessage()

	var closeErr *websocket.CloseError
	require.ErrorAs(t, err, &closeErr)
	assert.Equal(t, websocket.CloseInternalServerErr, closeErr.Code)
}

// A client that answers the pings keeps its WebSocket past the pong wait.
func TestStartWebRtcSignaling_KeepsAClientThatAnswers(t *testing.T) {
	t.Parallel()

	ka := defaultKeepAlive
	ka.pongWait, ka.pingPeriod = 300*time.Millisecond, 50*time.Millisecond
	gw, stub := startSignalingGateway(t, nil, ka)

	ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer ws.Close()

	// Reading answers the pings; the read gives up after three pong waits.
	_ = ws.SetReadDeadline(time.Now().Add(3 * ka.pongWait))
	_, _, err = ws.ReadMessage()

	var netErr net.Error
	require.ErrorAs(t, err, &netErr, "the gateway closed a client that answered: %v", err)
	assert.True(t, netErr.Timeout())

	select {
	case <-stub.ended:
		t.Fatal("the gateway ended the stream of a client that answered")
	default:
	}
}

// One address opens its share of signaling WebSockets; the next is refused with 429 before the
// upgrade, and a closed one gives its place back.
func TestStartWebRtcSignaling_BoundsTheConnectionsOfAnAddress(t *testing.T) {
	t.Parallel()

	gw, _ := startSignalingGateway(t, nil, defaultKeepAlive, func(h *handler) { h.conns = middleware.NewConnLimit(2, 100) })

	dial := func() (*websocket.Conn, *http.Response, error) {
		return websocket.DefaultDialer.Dial(wsURL(gw), nil)
	}

	first, _, err := dial() //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	second, _, err := dial() //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer second.Close()

	_, resp, err := dial()
	require.Error(t, err)
	require.NotNil(t, resp)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)

	_ = first.Close()

	require.Eventually(t, func() bool {
		ws, _, err := dial() //nolint:bodyclose // an upgraded handshake response has an empty body
		if err == nil {
			_ = ws.Close()
		}

		return err == nil
	}, 5*time.Second, 50*time.Millisecond, "the place of a closed connection is given back")
}

// A client that floods the hub with messages is closed with 1008 too_many_messages.
func TestStartWebRtcSignaling_ClosesAFloodingClient(t *testing.T) {
	t.Parallel()

	gw := startSignalingGatewayWith(t, nil, defaultKeepAlive, echoHub{}, func(h *handler) { h.messages, h.burst = 1, 3 })

	ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
	require.NoError(t, err)

	defer ws.Close()

	go func() {
		for range 20 {
			if ws.WriteJSON(map[string]any{"session_id": "s", "message_type": "candidate"}) != nil {
				return
			}
		}
	}()

	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))

	for {
		_, _, err = ws.ReadMessage()
		if err != nil {
			break
		}
	}

	var closeErr *websocket.CloseError
	require.ErrorAs(t, err, &closeErr)
	assert.Equal(t, websocket.ClosePolicyViolation, closeErr.Code)
	assert.Equal(t, "too_many_messages", closeErr.Text)
}
