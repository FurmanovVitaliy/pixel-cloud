package link

// WrtcSignalMessageType is the wrtc signal message type.
type WrtcSignalMessageType string

// WebRTC signaling message types.
const (
	WrtcSignalMessageTypeOffer     WrtcSignalMessageType = "MESSAGE_TYPE_OFFER"
	WrtcSignalMessageTypeAnswer    WrtcSignalMessageType = "MESSAGE_TYPE_ANSWER"
	WrtcSignalMessageTypeCandidate WrtcSignalMessageType = "MESSAGE_TYPE_CANDIDATE"
)

// WrtcSignalMessage is the wrtc signal message.
type WrtcSignalMessage struct {
	SessionID   string
	MessageType WrtcSignalMessageType
	// Payload is the SDP of an offer or an answer, or the candidate line.
	Payload string
	// SDPMid and SDPMLineIndex place a candidate in the session description.
	SDPMid        string
	SDPMLineIndex uint16
}
