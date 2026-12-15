package grpcapi

import (
	"context"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
)

// SignalingStreamWriter sends WebRTC signaling messages over a gRPC stream.
type SignalingStreamWriter struct {
	stream pb.StationNodeHub_StreamSignalingWebRTCServer
}

// NewSignalingStreamWriter creates a writer around the given signaling stream.
func NewSignalingStreamWriter(stream pb.StationNodeHub_StreamSignalingWebRTCServer) stations.SignalingWriter {
	return &SignalingStreamWriter{stream: stream}
}

// Send pushes a signaling message onto the stream.
func (w *SignalingStreamWriter) Send(ctx context.Context, msg stations.WebRTCSignalingMessage) error {
	protoSIGNALING := w.toProto(msg)
	return w.stream.Send(protoSIGNALING)
}

// Close ends the writer; the stream is closed by its owner.
func (w *SignalingStreamWriter) Close() error {
	return nil
}

func (w *SignalingStreamWriter) toProto(msg stations.WebRTCSignalingMessage) *pbWebRTC.WrtcSignalingMessage {
	switch msg.MessageType {
	case stations.WebRTCSignalingMessageTypeOffer:
		return &pbWebRTC.WrtcSignalingMessage{
			SessionId:   msg.SessionID,
			MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
			Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{
				SessionDescription: &pbWebRTC.SessionDescription{
					Sdp:  msg.SessionDescription.SDP,
					Type: msg.SessionDescription.Type,
				},
			},
		}

	case stations.WebRTCSignalingMessageTypeAnswer:
		return &pbWebRTC.WrtcSignalingMessage{
			SessionId:   msg.SessionID,
			MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
			Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{
				SessionDescription: &pbWebRTC.SessionDescription{
					Sdp:  msg.SessionDescription.SDP,
					Type: msg.SessionDescription.Type,
				},
			},
		}
	case stations.WebRTCSignalingMessageTypeCandidate:
		return &pbWebRTC.WrtcSignalingMessage{
			SessionId:   msg.SessionID,
			MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE,
			Payload: &pbWebRTC.WrtcSignalingMessage_IceCandidate{
				IceCandidate: &pbWebRTC.IceCandidate{
					Candidate:     msg.IceCandidate.Candidate,
					SdpMid:        msg.IceCandidate.SDPMid,
					SdpMlineIndex: msg.IceCandidate.SDPMLineIndex,
				},
			},
		}
	case stations.WebRTCSignalingMessageTypeClose:
		return &pbWebRTC.WrtcSignalingMessage{
			SessionId:   msg.SessionID,
			MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CLOSE,
			Error:       msg.Error,
		}
	case stations.WebRTCSignalingMessageTypeError:
		return &pbWebRTC.WrtcSignalingMessage{
			SessionId:   msg.SessionID,
			MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ERROR,
			Error:       msg.Error,
		}
	default:
		return nil
	}
}
