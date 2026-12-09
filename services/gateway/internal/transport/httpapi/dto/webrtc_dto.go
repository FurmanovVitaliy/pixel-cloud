package dto

import (
	"errors"
	"fmt"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
)

// ErrInvalidMessage marks a client message the gateway cannot pass to the hub.
var ErrInvalidMessage = errors.New("invalid signaling message")

// WebRTCMessageDTO is a Data Transfer Object for WebSocket JSON communication
// It allows clients to send message_type as string instead of protobuf enum number.
type WebRTCMessageDTO struct {
	SessionID          string                 `json:"session_id"`
	MessageType        string                 `json:"message_type"` // String version for JSON compatibility
	SessionDescription *SessionDescriptionDTO `json:"session_description,omitempty"`
	IceCandidate       *IceCandidateDTO       `json:"ice_candidate,omitempty"`
	Error              string                 `json:"error,omitempty"`
	// StationCert comes with the station's offer: the owner-signed StationCert, a JSON
	// {body, signature} document as text. The hub ignores one from the client.
	StationCert string `json:"station_cert,omitempty"`
}

// SessionDescriptionDTO is the session description DTO.
type SessionDescriptionDTO struct {
	SDP  string `json:"sdp"`
	Type string `json:"type"` // "offer" or "answer"
}

// IceCandidateDTO is the ice candidate DTO.
type IceCandidateDTO struct {
	Candidate     string `json:"candidate"`
	SDPMid        string `json:"sdp_mid"`
	SDPMLineIndex int32  `json:"sdp_mline_index"`
}

// ToProto converts WebRTCMessageDTO to protobuf WrtcSignalingMessage.
func (dto *WebRTCMessageDTO) ToProto() (*hub.WrtcSignalingMessage, error) {
	msg := &hub.WrtcSignalingMessage{
		SessionId: dto.SessionID,
		Error:     dto.Error,
	}

	// Convert string message_type to protobuf enum
	messageType, err := parseMessageType(dto.MessageType)
	if err != nil {
		return nil, err
	}

	msg.MessageType = messageType

	// The payload is one of the two: the proto keeps only one.
	if dto.SessionDescription != nil && dto.IceCandidate != nil {
		return nil, fmt.Errorf("%w: both session_description and ice_candidate are set", ErrInvalidMessage)
	}

	// Convert payload based on message type
	if dto.SessionDescription != nil {
		msg.Payload = &hub.WrtcSignalingMessage_SessionDescription{
			SessionDescription: &hub.SessionDescription{
				Sdp:  dto.SessionDescription.SDP,
				Type: dto.SessionDescription.Type,
			},
		}
	}

	if dto.IceCandidate != nil {
		msg.Payload = &hub.WrtcSignalingMessage_IceCandidate{
			IceCandidate: &hub.IceCandidate{
				Candidate:     dto.IceCandidate.Candidate,
				SdpMid:        dto.IceCandidate.SDPMid,
				SdpMlineIndex: dto.IceCandidate.SDPMLineIndex,
			},
		}
	}

	return msg, nil
}

// FromProto converts protobuf WrtcSignalingMessage to WebRTCMessageDTO.
func FromProto(msg *hub.WrtcSignalingMessage) *WebRTCMessageDTO {
	dto := &WebRTCMessageDTO{
		SessionID:   msg.SessionId,
		MessageType: messageTypeToString(msg.MessageType),
		Error:       msg.Error,
		StationCert: string(msg.StationCert),
	}

	// Convert payload
	switch payload := msg.Payload.(type) {
	case *hub.WrtcSignalingMessage_SessionDescription:
		dto.SessionDescription = &SessionDescriptionDTO{
			SDP:  payload.SessionDescription.Sdp,
			Type: payload.SessionDescription.Type,
		}
	case *hub.WrtcSignalingMessage_IceCandidate:
		dto.IceCandidate = &IceCandidateDTO{
			Candidate:     payload.IceCandidate.Candidate,
			SDPMid:        payload.IceCandidate.SdpMid,
			SDPMLineIndex: payload.IceCandidate.SdpMlineIndex,
		}
	}

	return dto
}

// parseMessageType converts string to protobuf enum.
func parseMessageType(typeStr string) (hub.WebRTCMessageType, error) {
	switch typeStr {
	case "MESSAGE_TYPE_OFFER", "offer":
		return hub.WebRTCMessageType_MESSAGE_TYPE_OFFER, nil
	case "MESSAGE_TYPE_ANSWER", "answer":
		return hub.WebRTCMessageType_MESSAGE_TYPE_ANSWER, nil
	case "MESSAGE_TYPE_CANDIDATE", "candidate":
		return hub.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE, nil
	case "MESSAGE_TYPE_CLOSE", "close":
		return hub.WebRTCMessageType_MESSAGE_TYPE_CLOSE, nil
	case "MESSAGE_TYPE_ERROR", "error":
		return hub.WebRTCMessageType_MESSAGE_TYPE_ERROR, nil
	default:
		return 0, fmt.Errorf("%w: unknown message type %q", ErrInvalidMessage, typeStr)
	}
}

// messageTypeToString converts protobuf enum to string.
func messageTypeToString(msgType hub.WebRTCMessageType) string {
	switch msgType {
	case hub.WebRTCMessageType_MESSAGE_TYPE_OFFER:
		return "MESSAGE_TYPE_OFFER"
	case hub.WebRTCMessageType_MESSAGE_TYPE_ANSWER:
		return "MESSAGE_TYPE_ANSWER"
	case hub.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE:
		return "MESSAGE_TYPE_CANDIDATE"
	case hub.WebRTCMessageType_MESSAGE_TYPE_CLOSE:
		return "MESSAGE_TYPE_CLOSE"
	case hub.WebRTCMessageType_MESSAGE_TYPE_ERROR:
		return "MESSAGE_TYPE_ERROR"
	default:
		return "UNKNOWN"
	}
}
