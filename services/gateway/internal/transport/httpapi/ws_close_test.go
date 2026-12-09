package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/dto"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCloseFor_MapsHubErrors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		err    error
		code   int
		reason string
	}{
		{"unknown or expired session", status.Error(codes.NotFound, "x"), 4404, "session_not_found"},
		{"another connection attached", status.Error(codes.FailedPrecondition, "x"), 4409, "session_busy"},
		{"station did not start the stream", status.Error(codes.Unavailable, "x"), 4503, "station_unavailable"},
		{"bad handshake", status.Error(codes.InvalidArgument, "x"), 4400, "bad_request"},
		{"not logged in", status.Error(codes.Unauthenticated, "x"), 4401, "unauthenticated"},
		{"blocked", status.Error(codes.PermissionDenied, "x"), 4403, "forbidden"},
		{"other hub failure", status.Error(codes.Internal, "x"), websocket.CloseInternalServerErr, "internal_error"},
		{"wrapped by the handler", fmt.Errorf("grpc recv: %w", status.Error(codes.NotFound, "x")), 4404, "session_not_found"},
		{"hub ended the stream normally", fmt.Errorf("grpc recv: %w", io.EOF), websocket.CloseNormalClosure, ""},
		{"client went away", fmt.Errorf("read ws: %w", errors.New("broken pipe")), websocket.CloseNormalClosure, ""},
		{"unknown message type", fmt.Errorf("convert dto: %w", invalidMessage(t, `{"message_type":"hello"}`)), 4400, "bad_request"},
		{"empty message type", fmt.Errorf("convert dto: %w", invalidMessage(t, `{"session_id":"s"}`)), 4400, "bad_request"},
		{"not JSON", fmt.Errorf("read ws: %w", jsonError(t, `{`)), 4400, "bad_request"},
		{"wrong JSON type", fmt.Errorf("read ws: %w", jsonError(t, `{"session_id":1}`)), 4400, "bad_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			code, reason := closeFor(tc.err)
			assert.Equal(t, tc.code, code)
			assert.Equal(t, tc.reason, reason)
		})
	}
}

func invalidMessage(t *testing.T, raw string) error {
	t.Helper()

	var msg dto.WebRTCMessageDTO
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatal(err)
	}

	_, err := msg.ToProto()
	if err == nil {
		t.Fatalf("%s converted without error", raw)
	}

	return err
}

func jsonError(t *testing.T, raw string) error {
	t.Helper()

	var msg dto.WebRTCMessageDTO

	err := json.Unmarshal([]byte(raw), &msg)
	if err == nil {
		t.Fatalf("%s decoded without error", raw)
	}

	return err
}
