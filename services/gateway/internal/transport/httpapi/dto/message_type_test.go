package dto

import (
	"testing"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every message type the client may name, short or long, reaches the hub as its enum and comes
// back under its long name.
func TestMessageTypes_RoundTrip(t *testing.T) {
	t.Parallel()

	for short, want := range map[string]hub.WebRTCMessageType{
		"offer":     hub.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		"answer":    hub.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
		"candidate": hub.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE,
		"close":     hub.WebRTCMessageType_MESSAGE_TYPE_CLOSE,
		"error":     hub.WebRTCMessageType_MESSAGE_TYPE_ERROR,
	} {
		long := want.String()

		for _, name := range []string{short, long} {
			msg, err := (&WebRTCMessageDTO{MessageType: name}).ToProto()
			require.NoError(t, err, name)
			assert.Equal(t, want, msg.GetMessageType(), name)
		}

		assert.Equal(t, long, FromProto(&hub.WrtcSignalingMessage{MessageType: want}).MessageType)
	}

	assert.Equal(t, "UNKNOWN", FromProto(&hub.WrtcSignalingMessage{MessageType: hub.WebRTCMessageType(99)}).MessageType)
}

// The hub's payloads and the station's certificate reach the client as they were.
func TestFromProto_KeepsThePayload(t *testing.T) {
	t.Parallel()

	sd := FromProto(&hub.WrtcSignalingMessage{
		SessionId:   "s",
		StationCert: []byte(`{"body":"b"}`),
		Payload: &hub.WrtcSignalingMessage_SessionDescription{
			SessionDescription: &hub.SessionDescription{Sdp: "v=0", Type: "offer"},
		},
	})
	assert.Equal(t, &SessionDescriptionDTO{SDP: "v=0", Type: "offer"}, sd.SessionDescription)
	assert.JSONEq(t, `{"body":"b"}`, sd.StationCert)

	ice := FromProto(&hub.WrtcSignalingMessage{Payload: &hub.WrtcSignalingMessage_IceCandidate{
		IceCandidate: &hub.IceCandidate{Candidate: "candidate:1", SdpMid: "0", SdpMlineIndex: 1},
	}})
	assert.Equal(t, &IceCandidateDTO{Candidate: "candidate:1", SDPMid: "0", SDPMLineIndex: 1}, ice.IceCandidate)
}

func TestToProto_KeepsTheIceCandidate(t *testing.T) {
	t.Parallel()

	out, err := (&WebRTCMessageDTO{
		MessageType:  "candidate",
		IceCandidate: &IceCandidateDTO{Candidate: "candidate:1", SDPMid: "0", SDPMLineIndex: 1},
	}).ToProto()
	require.NoError(t, err)

	got := out.GetIceCandidate()
	assert.Equal(t, "candidate:1", got.GetCandidate())
	assert.Equal(t, "0", got.GetSdpMid())
	assert.Equal(t, int32(1), got.GetSdpMlineIndex())
}
