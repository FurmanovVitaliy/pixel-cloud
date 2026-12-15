package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/dto"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
	"google.golang.org/grpc/metadata"
)

// keepAlive holds the timings of the signaling WebSocket.
type keepAlive struct {
	// pongWait is how long the client may stay silent: browsers answer pings on their
	// own, so a longer silence means a dead peer. A player whose network changed comes
	// back on a new connection, and the hub turns it away while the dead one is
	// attached: this is how long the player waits.
	pongWait   time.Duration
	pingPeriod time.Duration
	writeWait  time.Duration
	// closeWait is how long the client has to answer the close frame.
	closeWait time.Duration
}

var defaultKeepAlive = keepAlive{
	pongWait:   15 * time.Second,
	pingPeriod: 10 * time.Second,
	writeWait:  10 * time.Second,
	closeWait:  5 * time.Second,
}

// maxMessageSize bounds one client message; a browser's SDP answer is a few KiB.
const maxMessageSize = 16 << 10

// errTooManyMessages ends a signaling whose client sends more than its limit.
var errTooManyMessages = errors.New("too many signaling messages")

func (h *handler) StartWebRtcSignaling(w http.ResponseWriter, r *http.Request) {
	log := h.log
	ka := h.keepAlive

	// A place is taken before the upgrade: refusing then costs the gateway nothing.
	release, ok := h.conns.Acquire(r)
	if !ok {
		w.Header().Set("Retry-After", "10")
		http.Error(w, `{"code":8,"message":"too many connections, wait a moment"}`, http.StatusTooManyRequests)

		return
	}
	defer release()

	// Upgrade to WebSocket
	wsConn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.WarnContext(r.Context(), "signaling: WebSocket upgrade refused", slog.Any("error", err))
		return
	}
	defer func() { _ = wsConn.Close() }()

	wsConn.SetReadLimit(maxMessageSize)
	_ = wsConn.SetReadDeadline(time.Now().Add(ka.pongWait))
	wsConn.SetPongHandler(func(string) error {
		return wsConn.SetReadDeadline(time.Now().Add(ka.pongWait))
	})

	// Create gRPC stream
	ctx, cancel := context.WithCancel(signalingContext(r.Context(), r))
	defer cancel()

	grpcStream, err := h.hub.StreamSignalingWebRTC(ctx)
	if err != nil {
		log.ErrorContext(r.Context(), "signaling: no stream to the hub", slog.Any("error", err))
		// The client may be gone already; the handler returns either way.
		_ = wsConn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "Failed to establish stream"))

		return
	}
	defer func() { _ = grpcStream.CloseSend() }()

	var wg sync.WaitGroup

	errCh := make(chan error, 3)

	// Read messages from WebSocket and send to gRPC stream
	wg.Go(func() {
		errCh <- clientToHub(wsConn, grpcStream, rate.NewLimiter(h.messages, h.burst))
	})

	// Read messages from gRPC stream and send to WebSocket
	wg.Go(func() {
		errCh <- hubToClient(wsConn, grpcStream, ka)
	})

	// Ping the client so that a dead peer ends the read above by its deadline
	wg.Go(func() {
		if err := pingClient(ctx, wsConn, ka); err != nil { //coverage:ignore a client gone is seen by the read first
			errCh <- err
		}
	})

	// Wait for first error and trigger cancellation
	select {
	case err := <-errCh:
		cancel() // Cancel context to stop gRPC stream
		// The client learns why the hub ended the signaling from the close code. Every session ends
		// here, most by the client leaving: this is the one line about it, not an error.
		code, reason := closeFor(err)
		log.InfoContext(r.Context(), "signaling ended", slog.Int("close_code", code), slog.Any("cause", err))
		_ = wsConn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(ka.writeWait))
		// The client has a moment to answer the close frame; then the read gives up.
		_ = wsConn.SetReadDeadline(time.Now().Add(ka.closeWait))
	case <-ctx.Done(): //coverage:ignore the context of a hijacked request ends only with the process
	}

	// Wait for both goroutines to finish
	wg.Wait()
}

// clientToHub passes the client's messages to the hub until one fails.
// A client that sends more than its limiter allows is closed: signaling is an answer and a few
// dozen ICE candidates, and every message reaches the hub.
func clientToHub(wsConn *websocket.Conn, grpcStream hub.GatewayHub_StreamSignalingWebRTCClient, limiter *rate.Limiter) error {
	for {
		// Read WebSocket message into DTO (allows string enums)
		var msgDTO dto.WebRTCMessageDTO
		if err := wsConn.ReadJSON(&msgDTO); err != nil {
			return fmt.Errorf("read ws: %w", err)
		}

		if !limiter.Allow() {
			return errTooManyMessages
		}

		// Convert DTO to protobuf message
		protoMsg, err := msgDTO.ToProto()
		if err != nil {
			return fmt.Errorf("convert dto: %w", err)
		}

		// Send to gRPC stream
		if err := grpcStream.Send(protoMsg); err != nil { //coverage:ignore the hub ending the stream is seen by Recv first
			return fmt.Errorf("grpc send: %w", err)
		}
	}
}

// hubToClient passes the hub's messages to the client until one fails.
func hubToClient(wsConn *websocket.Conn, grpcStream hub.GatewayHub_StreamSignalingWebRTCClient, ka keepAlive) error {
	for {
		// Receive protobuf message from gRPC stream
		protoMsg, err := grpcStream.Recv()
		if err != nil {
			return fmt.Errorf("grpc recv: %w", err)
		}

		// Convert protobuf to DTO (with string enums for client)
		msgDTO := dto.FromProto(protoMsg)

		// Send to WebSocket as JSON
		_ = wsConn.SetWriteDeadline(time.Now().Add(ka.writeWait))
		if err := wsConn.WriteJSON(msgDTO); err != nil { //coverage:ignore a client gone is seen by the read first
			return fmt.Errorf("write ws: %w", err)
		}
	}
}

// pingClient pings the client until ctx is done or a ping fails.
func pingClient(ctx context.Context, wsConn *websocket.Conn, ka keepAlive) error {
	ticker := time.NewTicker(ka.pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := wsConn.WriteControl(websocket.PingMessage, nil, time.Now().Add(ka.writeWait)); err != nil { //coverage:ignore a client gone is seen by the read first
				return fmt.Errorf("ping ws: %w", err)
			}
		case <-ctx.Done():
			return nil
		}
	}
}

// signalingContext passes the player's cookies and user agent to the hub the way grpc-gateway
// does for POST /play, so the hub can ask auth who the player is.
func signalingContext(ctx context.Context, r *http.Request) context.Context {
	pairs := []string{"grpcgateway-user-agent", r.UserAgent()}
	if cookie := r.Header.Get("Cookie"); cookie != "" {
		pairs = append(pairs, "grpcgateway-cookie", cookie)
	}

	return metadata.AppendToOutgoingContext(ctx, pairs...)
}
