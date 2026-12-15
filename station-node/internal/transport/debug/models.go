package debug

import (
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
)

// ErrorResponse represents an error response.
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// SuccessResponse represents a generic success response.
type SuccessResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

// HealthResponse represents health check response.
type HealthResponse struct {
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
	Uptime    string    `json:"uptime,omitempty"`
}

// MonitoringCurrentResponse represents current monitoring data.
type MonitoringCurrentResponse struct {
	CPU     any `json:"cpu"`
	RAM     any `json:"ram"`
	GPU     any `json:"gpu"`
	Network any `json:"network"`
}

// ScannerGamesResponse represents scanner games list.
type ScannerGamesResponse struct {
	Games []library.Game `json:"games"`
	Hash  string         `json:"hash"`
	Count int            `json:"count"`
}

// TriggerScanRequest represents scanner trigger request.
type TriggerScanRequest struct {
	Force bool `json:"force"`
}

// SessionCreateRequest represents session creation request.
type SessionCreateRequest struct {
	SessionID    string `json:"session_id"`
	Username     string `json:"username"`
	GameID       string `json:"game_id"`
	InputVendor  string `json:"input_vendor,omitempty"`
	InputProduct string `json:"input_product,omitempty"`
}

// SessionStopRequest represents session stop request.
type SessionStopRequest struct {
	SessionID string `json:"session_id"`
}

// SessionListResponse represents running sessions and free slots.
type SessionListResponse struct {
	Sessions       []SessionInfo `json:"sessions"`
	AvailableSlots int           `json:"available_slots"`
}

// SessionInfo represents a running session.
type SessionInfo struct {
	SessionID   string    `json:"session_id"`
	Username    string    `json:"username"`
	GameID      string    `json:"game_id"`
	GameName    string    `json:"game_name"`
	Status      string    `json:"status"`
	ContainerID string    `json:"container_id"`
	VideoPort   int       `json:"video_port"`
	AudioPort   int       `json:"audio_port"`
	InputDevice string    `json:"input_device"`
	CreatedAt   time.Time `json:"created_at"`
}

// SessionStreamRequest asks the station to open the WebRTC connection of a session.
type SessionStreamRequest struct {
	SessionID string `json:"session_id"`
}

// SessionStreamResponse carries the offer of the station and all its ICE candidates.
type SessionStreamResponse struct {
	Offer      SessionDescription `json:"offer"`
	Candidates []IceCandidate     `json:"candidates"`
}

// SessionAnswerRequest carries the answer of the player.
type SessionAnswerRequest struct {
	SessionID string `json:"session_id"`
	SDP       string `json:"sdp"`
}

// SessionDescription mirrors RTCSessionDescriptionInit of the browser.
type SessionDescription struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

// IceCandidate mirrors RTCIceCandidateInit of the browser.
type IceCandidate struct {
	Candidate     string `json:"candidate"`
	SDPMid        string `json:"sdpMid"`
	SDPMLineIndex uint16 `json:"sdpMLineIndex"`
}
