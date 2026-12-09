package wrtc

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/pion/rtp"
)

// playoutDelayURI is the RTP header extension by which the sender bounds the receiver's buffer
// (libwebrtc's playout-delay). The page cannot ask WebKit for its buffer (jitterBufferTarget is
// not there), but WebKit's WebRTC is libwebrtc and reads the extension from the packets.
const playoutDelayURI = "http://www.webrtc.org/experiments/rtp-hdrext/playout-delay"

// The player's choice of latency on the input channel: {"type":"latency","mode":"fast"}.
const (
	messageLatency = "latency"
	latencyFast    = "fast"
)

// libwebrtc's own bounds, 0..10 s: the browser chooses again.
var playoutSmooth = playoutDelay(0, 1000)

// The most a pinned buffer may be: from half a second libwebrtc's buffer is no faster.
const playoutFastMostMs = 500

func playoutDelay(minTens, maxTens uint16) []byte {
	ext, err := rtp.PlayoutDelayExtension{MinDelay: minTens, MaxDelay: maxTens}.Marshal()
	if err != nil {
		panic(err)
	}

	return ext
}

// handleInput takes the player's latency choice and passes the rest of the input channel on.
func (p *Peer) handleInput(data []byte) {
	if mode, ok := latencyChoice(data); ok {
		if mode.Mode == latencyFast || mode.Ms > 0 {
			// Exactly this much, in either choice: libwebrtc leaves the render time of each
			// frame at zero for min 0 and max up to 500 ms, and WebKit shows no such frame
			// (iPad). Fast without ms is 0/0 and smooth without it the browser's
			// own bounds, as the first pages asked.
			tens := uint16(min(max(mode.Ms, 0), playoutFastMostMs) / 10)
			ext := playoutDelay(tens, tens)
			p.playout.Store(&ext)
		} else {
			p.playout.Store(&playoutSmooth)
		}

		return
	}

	if p.handlers.OnInput != nil {
		p.handlers.OnInput(data)
	}
}

type latencyMessage struct {
	Type string `json:"type"`
	Mode string `json:"mode"`
	// Ms is the buffer fast asks for.
	Ms int `json:"ms"`
}

func latencyChoice(data []byte) (latencyMessage, bool) {
	if !bytes.Contains(data, []byte(`"`+messageLatency+`"`)) {
		return latencyMessage{}, false
	}

	var msg latencyMessage
	if json.Unmarshal(data, &msg) != nil || msg.Type != messageLatency {
		return latencyMessage{}, false
	}

	return msg, true
}

// videoPacket is a packet of the video stream as it goes out: with the player's buffer in it
// once the player chose one and the browser took the extension.
func (p *Peer) videoPacket(raw []byte) (*rtp.Packet, error) {
	packet := &rtp.Packet{}
	if err := packet.Unmarshal(raw); err != nil {
		return nil, fmt.Errorf("read video packet: %w", err)
	}

	id := p.playoutID.Load()
	ext := p.playout.Load()

	if id == 0 || id > 14 || ext == nil {
		return packet, nil
	}

	if err := packet.SetExtension(byte(id&0x0f), *ext); err != nil {
		return nil, fmt.Errorf("add playout delay: %w", err)
	}

	return packet, nil
}
