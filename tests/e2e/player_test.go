//go:build e2e

package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// wireMessage is the signaling WebSocket's JSON (frontend/src/features/play/session/signaling.ts).
type wireMessage struct {
	SessionID          string           `json:"session_id,omitempty"`
	MessageType        string           `json:"message_type"`
	SessionDescription *wireDescription `json:"session_description,omitempty"`
	IceCandidate       *wireCandidate   `json:"ice_candidate,omitempty"`
	Error              string           `json:"error,omitempty"`
}

type wireDescription struct {
	SDP  string `json:"sdp"`
	Type string `json:"type"`
}

type wireCandidate struct {
	Candidate     string `json:"candidate"`
	SDPMid        string `json:"sdp_mid"`
	SDPMLineIndex uint16 `json:"sdp_mline_index"`
}

// player is a browser's play page without the browser: the signaling WebSocket and a pion peer
// that answers the station's offer, counts what comes on the tracks and speaks on the channels.
type player struct {
	ws   *websocket.Conn
	wsMu sync.Mutex
	peer *webrtc.PeerConnection

	connected chan struct{}
	failed    chan error
	states    chan string // the keys channel's start states: waiting, starting, running, failed: <reason>

	videoPackets atomic.Int64
	keyFrames    atomic.Int64
	audioPackets atomic.Int64
	videoCodec   atomic.Value

	padMu sync.Mutex
	pad   *webrtc.DataChannel
	seq   int
}

// newAPI takes H.264 and Opus only, as a browser without H.265 does: the station then
// streams the codec the test reads key frames of.
func newAPI() (*webrtc.API, error) {
	media := &webrtc.MediaEngine{}

	if err := media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
			SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		},
		PayloadType: 96,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, err
	}

	if err := media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1"},
		PayloadType:        111,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}

	registry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(media, registry); err != nil {
		return nil, err
	}

	return webrtc.NewAPI(webrtc.WithMediaEngine(media), webrtc.WithInterceptorRegistry(registry)), nil
}

// connect opens the signaling WebSocket for the session with the site's cookies and starts
// answering the station.
func connect(s *site, sessionID string) (*player, error) {
	api, err := newAPI()
	if err != nil {
		return nil, err
	}

	peer, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}

	header := http.Header{"Origin": {s.url}}
	dialer := websocket.Dialer{TLSClientConfig: s.tls.Clone(), Jar: s.http.Jar, HandshakeTimeout: 10 * time.Second}

	ws, res, err := dialer.Dial("wss"+strings.TrimPrefix(s.url, "https")+"/play", header)
	if res != nil {
		_ = res.Body.Close()
	}

	if err != nil {
		_ = peer.Close()
		return nil, fmt.Errorf("WS /play: %w", err)
	}

	p := &player{
		ws: ws, peer: peer,
		connected: make(chan struct{}), failed: make(chan error, 4), states: make(chan string, 16),
	}
	p.watchPeer()

	if err := p.send(wireMessage{SessionID: sessionID, MessageType: "answer"}); err != nil {
		p.close()
		return nil, err
	}

	go p.signal()

	return p, nil
}

func (p *player) send(m wireMessage) error {
	p.wsMu.Lock()
	defer p.wsMu.Unlock()

	return p.ws.WriteJSON(m)
}

func (p *player) fail(err error) {
	select {
	case p.failed <- err:
	default:
	}
}

// signal reads the station's offer and candidates until the WebSocket closes.
func (p *player) signal() {
	var (
		pending  []webrtc.ICECandidateInit
		answered bool
	)

	for {
		var m wireMessage
		if err := p.ws.ReadJSON(&m); err != nil {
			if !answered {
				p.fail(fmt.Errorf("signaling closed before the offer: %w", err))
			}

			return
		}

		kind := strings.ToLower(strings.TrimPrefix(m.MessageType, "MESSAGE_TYPE_"))

		switch {
		case kind == "offer" && m.SessionDescription != nil:
			if err := p.answer(m.SessionDescription.SDP); err != nil {
				p.fail(err)
				return
			}

			answered = true

			for _, c := range pending {
				_ = p.peer.AddICECandidate(c)
			}

			pending = nil
		case kind == "candidate" && m.IceCandidate != nil:
			index := m.IceCandidate.SDPMLineIndex
			c := webrtc.ICECandidateInit{Candidate: m.IceCandidate.Candidate, SDPMid: &m.IceCandidate.SDPMid, SDPMLineIndex: &index}

			if !answered {
				pending = append(pending, c)
			} else if err := p.peer.AddICECandidate(c); err != nil {
				p.fail(fmt.Errorf("the station's candidate: %w", err))
			}
		case kind == "error":
			p.fail(fmt.Errorf("signaling error: %s", m.Error))
		}
	}
}

func (p *player) answer(sdp string) error {
	if err := p.peer.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sdp}); err != nil {
		return fmt.Errorf("the station's offer: %w", err)
	}

	answer, err := p.peer.CreateAnswer(nil)
	if err != nil {
		return err
	}

	if err := p.peer.SetLocalDescription(answer); err != nil {
		return err
	}

	return p.send(wireMessage{MessageType: "answer", SessionDescription: &wireDescription{SDP: answer.SDP, Type: "answer"}})
}

func (p *player) watchPeer() {
	p.peer.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}

		init := c.ToJSON()
		wc := &wireCandidate{Candidate: init.Candidate}

		if init.SDPMid != nil {
			wc.SDPMid = *init.SDPMid
		}

		if init.SDPMLineIndex != nil {
			wc.SDPMLineIndex = *init.SDPMLineIndex
		}

		_ = p.send(wireMessage{MessageType: "candidate", IceCandidate: wc})
	})

	var once sync.Once

	p.peer.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		switch s { //nolint:exhaustive // only these two states end the wait
		case webrtc.PeerConnectionStateConnected:
			once.Do(func() { close(p.connected) })
		case webrtc.PeerConnectionStateFailed:
			p.fail(errors.New("the WebRTC connection failed"))
		}
	})

	p.peer.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeVideo {
			p.videoCodec.Store(track.Codec().MimeType)
			// A key frame now, as the page asks for one when its decoder starts.
			_ = p.peer.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(track.SSRC())}})
		}

		for {
			packet, _, err := track.ReadRTP()
			if err != nil {
				return
			}

			if track.Kind() != webrtc.RTPCodecTypeVideo {
				p.audioPackets.Add(1)
				continue
			}

			p.videoPackets.Add(1)

			if h264KeyFrame(packet.Payload) {
				p.keyFrames.Add(1)
			}
		}
	})

	p.peer.OnDataChannel(func(ch *webrtc.DataChannel) {
		switch ch.Label() {
		case "keys":
			ch.OnMessage(func(msg webrtc.DataChannelMessage) { p.onKeys(ch, msg.Data) })
		case "pad":
			ch.OnOpen(func() {
				p.padMu.Lock()
				p.pad = ch
				p.padMu.Unlock()
			})
		}
	})
}

// onKeys answers the station's wait for the keys with a clean profile, as the page's "Play
// without saves" does, and passes on how the start goes.
func (p *player) onKeys(ch *webrtc.DataChannel, data []byte) {
	var msg struct {
		State  string `json:"state"`
		Reason string `json:"reason"`
	}

	if json.Unmarshal(data, &msg) != nil || msg.State == "" {
		return
	}

	state := msg.State
	if state == "failed" {
		state += ": " + msg.Reason
	}

	select {
	case p.states <- state:
	default:
	}

	if msg.State == "waiting" {
		if err := ch.SendText(`{"clean":true}`); err != nil {
			p.fail(fmt.Errorf("the keys channel: %w", err))
		}
	}
}

// pressSouth presses the pad's south button (A on an Xbox pad) and lets it go, each state sent a
// few times: the pad channel loses messages and the station drops an old seq.
func (p *player) pressSouth() error {
	p.padMu.Lock()
	defer p.padMu.Unlock()

	if p.pad == nil {
		return errors.New("the station's pad channel is not open")
	}

	for _, pressed := range []int{1, 0} {
		p.seq++

		state := map[string]any{"seq": p.seq, "btn16": 0, "axes0": map[string]float64{"x": 0, "y": 0}, "axes1": map[string]float64{"x": 0, "y": 0}}
		for i := range 16 {
			state[fmt.Sprintf("btn%d", i)] = 0
		}

		state["btn0"] = pressed

		data, err := json.Marshal(state)
		if err != nil {
			return err
		}

		for range 3 {
			if err := p.pad.SendText(string(data)); err != nil {
				return err
			}

			time.Sleep(30 * time.Millisecond)
		}

		time.Sleep(200 * time.Millisecond)
	}

	return nil
}

func (p *player) close() {
	_ = p.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	_ = p.ws.Close()
	_ = p.peer.Close()
}
