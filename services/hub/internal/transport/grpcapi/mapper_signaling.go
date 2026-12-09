package grpcapi

import (
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

// ToBindPlayerInputDTO converts a bind player request with location to a domain DTO.
func ToBindPlayerInputDTO(req *pb.BindPlayerRequest, lat, lon float64) play.BindPlayerInputDTO {
	return play.BindPlayerInputDTO{
		GameID:        req.GetGameId(),
		InputType:     string(req.GetPlayerEnv().GetInputType()),
		InputVendor:   req.GetPlayerEnv().GetInputVendor(),
		InputProduct:  req.GetPlayerEnv().GetInputProduct(),
		DisplayHeight: int(req.GetPlayerEnv().GetDisplayHeight()),
		DisplayWidth:  int(req.GetPlayerEnv().GetDisplayWidth()),
		Platform:      string(req.GetPlayerEnv().GetPlatform()),
		Lat:           lat,
		Lon:           lon,
	}
}

// ToWebRTCSignalingMessage converts protobuf to domain model.
func ToWebRTCSignalingMessage(msg *pbWebRTC.WrtcSignalingMessage) stations.WebRTCSignalingMessage {
	domainMsg := stations.WebRTCSignalingMessage{
		SessionID:   msg.GetSessionId(),
		StationName: msg.GetStationName(),
		MessageType: stations.WebRTCSignalingMessageType(msg.GetMessageType().String()),
		Error:       msg.GetError(),
	}

	// Only set SessionDescription if present
	if msg.GetSessionDescription() != nil {
		domainMsg.SessionDescription = &stations.SessionDescription{
			SDP:  msg.GetSessionDescription().GetSdp(),
			Type: msg.GetSessionDescription().GetType(),
		}
	}

	// Only set IceCandidate if present
	if msg.GetIceCandidate() != nil {
		domainMsg.IceCandidate = &stations.IceCandidate{
			Candidate:     msg.GetIceCandidate().GetCandidate(),
			SDPMid:        msg.GetIceCandidate().GetSdpMid(),
			SDPMLineIndex: msg.GetIceCandidate().GetSdpMlineIndex(),
		}
	}

	return domainMsg
}

// FromWebRTCSignalingMessage converts domain model to protobuf.
func FromWebRTCSignalingMessage(msg *stations.WebRTCSignalingMessage) *pbWebRTC.WrtcSignalingMessage {
	protoMsg := &pbWebRTC.WrtcSignalingMessage{
		SessionId:   msg.SessionID,
		StationName: msg.StationName,
		Error:       msg.Error,
		StationCert: msg.StationCert,
	}

	// Map message type
	switch string(msg.MessageType) {
	case "MESSAGE_TYPE_OFFER":
		protoMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER
	case "MESSAGE_TYPE_ANSWER":
		protoMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER
	case "MESSAGE_TYPE_CANDIDATE":
		protoMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE
	case "MESSAGE_TYPE_CLOSE":
		protoMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CLOSE
	case "MESSAGE_TYPE_ERROR":
		protoMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ERROR
	}

	// Set SessionDescription if present
	if msg.SessionDescription != nil {
		protoMsg.Payload = &pbWebRTC.WrtcSignalingMessage_SessionDescription{
			SessionDescription: &pbWebRTC.SessionDescription{
				Sdp:  msg.SessionDescription.SDP,
				Type: msg.SessionDescription.Type,
			},
		}
	}

	// Set IceCandidate if present
	if msg.IceCandidate != nil {
		protoMsg.Payload = &pbWebRTC.WrtcSignalingMessage_IceCandidate{
			IceCandidate: &pbWebRTC.IceCandidate{
				Candidate:     msg.IceCandidate.Candidate,
				SdpMid:        msg.IceCandidate.SDPMid,
				SdpMlineIndex: msg.IceCandidate.SDPMLineIndex,
			},
		}
	}

	return protoMsg
}
