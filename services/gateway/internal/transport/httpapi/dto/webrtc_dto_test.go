package dto

import (
	"testing"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToProto_RejectsBothPayloads(t *testing.T) {
	t.Parallel()

	msg := WebRTCMessageDTO{
		MessageType:        "answer",
		SessionDescription: &SessionDescriptionDTO{SDP: "v=0", Type: "answer"},
		IceCandidate:       &IceCandidateDTO{Candidate: "candidate:1"},
	}

	_, err := msg.ToProto()
	assert.ErrorIs(t, err, ErrInvalidMessage, "got %v", err)
}

func TestToProto_RejectsUnknownType(t *testing.T) {
	t.Parallel()

	_, err := (&WebRTCMessageDTO{MessageType: ""}).ToProto()
	assert.ErrorIs(t, err, ErrInvalidMessage, "got %v", err)
}

func TestToProto_KeepsTheSessionDescription(t *testing.T) {
	t.Parallel()

	msg := WebRTCMessageDTO{
		SessionID:          "s",
		MessageType:        "answer",
		SessionDescription: &SessionDescriptionDTO{SDP: "v=0", Type: "answer"},
	}

	out, err := msg.ToProto()
	require.NoError(t, err)
	assert.Equal(t, "v=0", out.GetSessionDescription().GetSdp())
}

// The offer reaches the browser with the station's certificate as the JSON text it was signed as.
func TestFromProto_KeepsTheStationCert(t *testing.T) {
	t.Parallel()

	cert := `{"body":"e30=","signature":"c2ln"}`
	msg := FromProto(&hub.WrtcSignalingMessage{
		MessageType: hub.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		StationCert: []byte(cert),
	})

	assert.Equal(t, cert, msg.StationCert)
}
