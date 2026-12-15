package web

import (
	"errors"
	"strings"

	pbPlayer "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
)

// errInvalidMessage: a signaling message that is not one.
var errInvalidMessage = errors.New("invalid signaling message")

// gameDTO is a game as the site's library shows it.
type gameDTO struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	PosterURL   string   `json:"posterUrl"`
	Platform    string   `json:"platform"`
	Rating      float32  `json:"rating"`
	Summary     string   `json:"summary"`
	Trailers    []string `json:"trailers"`
	Screenshots []string `json:"screenshots"`
	Genres      []string `json:"genres"`
	ReleaseDate int32    `json:"releaseDate"`
	AgeRating   string   `json:"ageRating"`
	Publisher   string   `json:"publisher"`
	Developer   string   `json:"developer"`
}

func toGameDTO(e showcase.Entry) gameDTO {
	return gameDTO{
		ID:          e.Game.ID,
		Name:        e.Card.Name,
		URL:         e.Card.URL,
		PosterURL:   e.Card.Poster,
		Platform:    "Linux",
		Rating:      e.Card.Rating,
		Summary:     e.Card.Summary,
		Trailers:    []string{},
		Screenshots: orEmpty(e.Card.Screenshots),
		Genres:      orEmpty(e.Card.Genres),
		ReleaseDate: e.Card.ReleaseDate,
		AgeRating:   e.Card.AgeRating,
		Publisher:   e.Card.Publisher,
		Developer:   e.Card.Developer,
	}
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}

	return s
}

type catalogDTO struct {
	Games          []gameDTO `json:"games"`
	SessionSeconds int64     `json:"sessionSeconds"`
}

// playerEnvDTO is the browser's screen and input, with the enums by name.
type playerEnvDTO struct {
	Platform      string `json:"platform"`
	DisplayWidth  int32  `json:"displayWidth"`
	DisplayHeight int32  `json:"displayHeight"`
	InputType     string `json:"inputType"`
	InputVendor   string `json:"inputVendor"`
	InputProduct  string `json:"inputProduct"`
}

func (p playerEnvDTO) toDomain() showcase.PlayerEnv {
	return showcase.PlayerEnv{
		Platform:      pbPlayer.Platform_value[p.Platform],
		InputType:     pbPlayer.Input_value[p.InputType],
		DisplayWidth:  p.DisplayWidth,
		DisplayHeight: p.DisplayHeight,
		InputVendor:   p.InputVendor,
		InputProduct:  p.InputProduct,
	}
}

type playDTO struct {
	GameID    string       `json:"gameId"`
	PlayerEnv playerEnvDTO `json:"playerEnv"`
}

type boundDTO struct {
	SessionID   string `json:"sessionId"`
	DemoToken   string `json:"demoToken"`
	ExpiresAtMs int64  `json:"expiresAtMs"`
}

type endDTO struct {
	SessionID string `json:"sessionId"`
	DemoToken string `json:"demoToken"`
}

type iceServerDTO struct {
	URLs []string `json:"urls"`
}

type iceServersDTO struct {
	IceServers []iceServerDTO `json:"iceServers"`
}

type errorDTO struct {
	Message     string `json:"message"`
	ServiceCode string `json:"service_code"`
}

// signalDTO is a signaling message as the site's play protocol carries it.
type signalDTO struct {
	SessionID          string      `json:"session_id"`
	MessageType        string      `json:"message_type"`
	SessionDescription *sdpDTO     `json:"session_description,omitempty"`
	IceCandidate       *iceCandDTO `json:"ice_candidate,omitempty"`
	Error              string      `json:"error,omitempty"`
}

type sdpDTO struct {
	SDP  string `json:"sdp"`
	Type string `json:"type"`
}

type iceCandDTO struct {
	Candidate     string `json:"candidate"`
	SDPMid        string `json:"sdp_mid"`
	SDPMLineIndex int32  `json:"sdp_mline_index"`
}

// messageTypes are the type names the protocol knows, short or as the enum.
var messageTypes = map[string]pbWebRTC.WebRTCMessageType{
	"offer":     pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
	"answer":    pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
	"candidate": pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE,
	"close":     pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CLOSE,
	"error":     pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ERROR,
}

func (d *signalDTO) toProto() (*pbWebRTC.WrtcSignalingMessage, error) {
	kind, ok := messageTypes[strings.ToLower(d.MessageType)]
	if !ok {
		if v, known := pbWebRTC.WebRTCMessageType_value[d.MessageType]; known {
			kind, ok = pbWebRTC.WebRTCMessageType(v), true
		}
	}

	if !ok || (d.SessionDescription != nil && d.IceCandidate != nil) {
		return nil, errInvalidMessage
	}

	msg := &pbWebRTC.WrtcSignalingMessage{SessionId: d.SessionID, MessageType: kind, Error: d.Error}

	switch {
	case d.SessionDescription != nil:
		msg.Payload = &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{
			Sdp: d.SessionDescription.SDP, Type: d.SessionDescription.Type,
		}}
	case d.IceCandidate != nil:
		msg.Payload = &pbWebRTC.WrtcSignalingMessage_IceCandidate{IceCandidate: &pbWebRTC.IceCandidate{
			Candidate: d.IceCandidate.Candidate, SdpMid: d.IceCandidate.SDPMid, SdpMlineIndex: d.IceCandidate.SDPMLineIndex,
		}}
	}

	return msg, nil
}

func fromProto(msg *pbWebRTC.WrtcSignalingMessage) *signalDTO {
	out := &signalDTO{SessionID: msg.GetSessionId(), MessageType: msg.GetMessageType().String(), Error: msg.GetError()}

	if sd := msg.GetSessionDescription(); sd != nil {
		out.SessionDescription = &sdpDTO{SDP: sd.GetSdp(), Type: sd.GetType()}
	}

	if ice := msg.GetIceCandidate(); ice != nil {
		out.IceCandidate = &iceCandDTO{Candidate: ice.GetCandidate(), SDPMid: ice.GetSdpMid(), SDPMLineIndex: ice.GetSdpMlineIndex()}
	}

	return out
}
