package stations

// WebRTC signaling message types.
const (
	WebRTCSignalingMessageTypeOffer     WebRTCSignalingMessageType = "MESSAGE_TYPE_OFFER"
	WebRTCSignalingMessageTypeAnswer    WebRTCSignalingMessageType = "MESSAGE_TYPE_ANSWER"
	WebRTCSignalingMessageTypeCandidate WebRTCSignalingMessageType = "MESSAGE_TYPE_CANDIDATE"
	WebRTCSignalingMessageTypeClose     WebRTCSignalingMessageType = "MESSAGE_TYPE_CLOSE"
	WebRTCSignalingMessageTypeError     WebRTCSignalingMessageType = "MESSAGE_TYPE_ERROR"
)

// WebRTCSignalingMessageType is the web r t c signaling message type.
type WebRTCSignalingMessageType string

// SessionDescription is the session description.
type SessionDescription struct {
	SDP  string
	Type string
}

// IceCandidate is the ice candidate.
type IceCandidate struct {
	Candidate     string
	SDPMid        string
	SDPMLineIndex int32
}

// WebRTCSignalingMessage is the web r t c signaling message.
type WebRTCSignalingMessage struct {
	SessionID          string
	StationName        string
	MessageType        WebRTCSignalingMessageType
	SessionDescription *SessionDescription
	IceCandidate       *IceCandidate
	Error              string
	// StationCert is the owner-signed StationCert the hub puts on an offer for the player.
	StationCert []byte
}
