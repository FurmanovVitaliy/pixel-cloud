package httpapi

import (
	"encoding/json"
	"errors"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/dto"
	"github.com/gorilla/websocket"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Close codes of the signaling WebSocket for errors of the hub. The 4000–4999
// range belongs to the application; the reason is a stable token for the client.
const (
	closeBadRequest         = 4400 // the handshake or a message is invalid
	closeUnauthenticated    = 4401 // not logged in or the session was revoked: log in
	closeForbidden          = 4403 // the account is blocked
	closeSessionNotFound    = 4404 // unknown or expired session: start over with POST /play
	closeSessionBusy        = 4409 // another connection is attached: retry later
	closeStationUnavailable = 4503 // the station did not start the stream, the session is gone
)

// closeFor picks the close code and reason the client gets when the signaling ends with
// err. A message the gateway cannot read is the client's error too. Other errors that are
// not hub statuses — the client or the hub ending the stream — close normally.
func closeFor(err error) (int, string) {
	if errors.Is(err, errTooManyMessages) {
		return websocket.ClosePolicyViolation, "too_many_messages"
	}

	if invalidClientMessage(err) {
		return closeBadRequest, "bad_request"
	}

	st, ok := status.FromError(err)
	if !ok || err == nil {
		return websocket.CloseNormalClosure, ""
	}

	switch st.Code() {
	case codes.InvalidArgument:
		return closeBadRequest, "bad_request"
	case codes.Unauthenticated:
		return closeUnauthenticated, "unauthenticated"
	case codes.PermissionDenied:
		return closeForbidden, "forbidden"
	case codes.NotFound:
		return closeSessionNotFound, "session_not_found"
	case codes.FailedPrecondition:
		return closeSessionBusy, "session_busy"
	case codes.Unavailable:
		return closeStationUnavailable, "station_unavailable"
	default:
		return websocket.CloseInternalServerErr, "internal_error"
	}
}

// invalidClientMessage reports whether err comes from a client message that is not valid
// JSON or not a valid signaling message.
func invalidClientMessage(err error) bool {
	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
	)

	return errors.Is(err, dto.ErrInvalidMessage) || errors.As(err, &syntaxErr) || errors.As(err, &typeErr)
}
