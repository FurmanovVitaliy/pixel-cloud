package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
)

// maxMessageSize bounds one visitor message; a browser's SDP answer is a few KiB.
const maxMessageSize = 16 << 10

// The close codes of the site's play protocol, the gateway's for GET /play.
const (
	closeBadRequest         = 4400
	closeSessionNotFound    = 4404
	closeSessionBusy        = 4409
	closeStationUnavailable = 4503
)

var (
	errTooManyMessages = errors.New("too many signaling messages")
	errSessionEnded    = errors.New("the session ended")
	errStationGone     = errors.New("the station's signaling is gone")
)

// signal is a visitor's signaling: the first message names the session, the token is in the
// query (a browser's WebSocket carries no header of its own).
func (h *Handler) signal(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // the upgrader answered the request
	}
	defer func() { _ = conn.Close() }()

	ka := h.opts.KeepAlive

	conn.SetReadLimit(maxMessageSize)
	_ = conn.SetReadDeadline(time.Now().Add(ka.PongWait))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(ka.PongWait)) })

	err = h.relay(r.Context(), conn, token)
	code, reason := closeFor(err)
	h.log.InfoContext(r.Context(), "demo signaling ended", slog.Int("close_code", code), slog.Any("cause", err))
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(ka.WriteWait))
}

// relay attaches the visitor to their session and passes the signaling both ways until one
// side ends.
func (h *Handler) relay(ctx context.Context, conn *websocket.Conn, token string) error {
	var first signalDTO
	if err := conn.ReadJSON(&first); err != nil {
		return fmt.Errorf("read ws: %w", err)
	}

	sessionID := first.SessionID
	if sessionID == "" {
		return errInvalidMessage
	}

	fromStation, ok := h.signaling.Attach(sessionID)
	if !ok {
		return showcase.ErrAttached
	}
	defer h.signaling.Detach(sessionID, fromStation)

	if err := h.showcase.Connect(ctx, sessionID, token); err != nil {
		return err
	}
	defer h.showcase.Disconnect(context.WithoutCancel(ctx), sessionID)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, 3)

	go func() { errCh <- h.visitorToStation(ctx, conn, sessionID, &first) }()
	go func() { errCh <- stationToVisitor(ctx, conn, fromStation, h.opts.KeepAlive) }()
	go func() { errCh <- ping(ctx, conn, h.opts.KeepAlive) }()

	return <-errCh
}

// visitorToStation passes the visitor's messages to the station, always under the visitor's own
// session. The first one is the handshake that names the session: it goes on only when it also
// carries an answer or a candidate, as the hub's does; the station takes an answer with no SDP
// as one, fails it, and cannot take the real one after.
func (h *Handler) visitorToStation(ctx context.Context, conn *websocket.Conn, sessionID string, first *signalDTO) error {
	limiter := rate.NewLimiter(rate.Limit(h.opts.MessagesPerSecond), h.opts.MessageBurst)

	msg, forward := first, first.SessionDescription != nil || first.IceCandidate != nil
	for {
		if forward {
			if !limiter.Allow() {
				return errTooManyMessages
			}

			out, err := msg.toProto()
			if err != nil {
				return err
			}

			out.SessionId = sessionID
			if err := h.signaling.ToStation(ctx, out); err != nil {
				return fmt.Errorf("%w: %w", errStationGone, err)
			}
		}

		msg, forward = &signalDTO{}, true
		if err := conn.ReadJSON(msg); err != nil {
			return fmt.Errorf("read ws: %w", err)
		}
	}
}

// stationToVisitor passes the station's messages to the visitor until the session ends or the
// connection does.
func stationToVisitor(ctx context.Context, conn *websocket.Conn, fromStation <-chan *pbWebRTC.WrtcSignalingMessage, ka KeepAlive) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, open := <-fromStation:
			if !open {
				return errSessionEnded
			}

			_ = conn.SetWriteDeadline(time.Now().Add(ka.WriteWait))
			if err := conn.WriteJSON(fromProto(msg)); err != nil { //coverage:ignore a visitor gone is seen by the read first
				return fmt.Errorf("write ws: %w", err)
			}
		}
	}
}

// ping pings the visitor so that a dead peer ends the read by its deadline.
func ping(ctx context.Context, conn *websocket.Conn, ka KeepAlive) error {
	ticker := time.NewTicker(ka.PingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(ka.WriteWait)); err != nil { //coverage:ignore a visitor gone is seen by the read first
				return fmt.Errorf("ping ws: %w", err)
			}
		case <-ctx.Done():
			return nil
		}
	}
}

// closeFor is the close code the visitor learns why the signaling ended by.
func closeFor(err error) (int, string) {
	switch {
	case errors.Is(err, errTooManyMessages):
		return websocket.ClosePolicyViolation, "too_many_messages"
	case errors.Is(err, errInvalidMessage):
		return closeBadRequest, "bad_request"
	case errors.Is(err, showcase.ErrNotFound), errors.Is(err, errSessionEnded):
		return closeSessionNotFound, "session_not_found"
	case errors.Is(err, showcase.ErrAttached):
		return closeSessionBusy, "session_busy"
	case errors.Is(err, showcase.ErrStation), errors.Is(err, showcase.ErrNoStation):
		return closeStationUnavailable, "station_unavailable"
	case errors.Is(err, errStationGone):
		return closeStationUnavailable, "station_unavailable"
	case isJSONError(err):
		return closeBadRequest, "bad_request"
	default:
		return websocket.CloseNormalClosure, ""
	}
}

// isJSONError tells whether err is a visitor's message that is not valid JSON.
func isJSONError(err error) bool {
	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
	)

	return errors.As(err, &syntaxErr) || errors.As(err, &typeErr)
}
