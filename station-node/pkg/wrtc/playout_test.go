package wrtc

import (
	"log/slog"
	"testing"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answer answers the station's offer as a browser that takes H.264 and, if asked, the
// playout-delay extension.
func answer(t *testing.T, offer string, playout bool) string {
	t.Helper()

	media := &webrtc.MediaEngine{}
	require.NoError(t, media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
			SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		},
		PayloadType: 102,
	}, webrtc.RTPCodecTypeVideo))
	require.NoError(t, media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2},
		PayloadType:        111,
	}, webrtc.RTPCodecTypeAudio))

	if playout {
		require.NoError(t, media.RegisterHeaderExtension(
			webrtc.RTPHeaderExtensionCapability{URI: playoutDelayURI}, webrtc.RTPCodecTypeVideo))
	}

	pc, err := webrtc.NewAPI(webrtc.WithMediaEngine(media)).NewPeerConnection(webrtc.Configuration{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = pc.Close() })
	require.NoError(t, pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}))
	desc, err := pc.CreateAnswer(nil)
	require.NoError(t, err)
	require.NoError(t, pc.SetLocalDescription(desc))

	return desc.SDP
}

func connected(t *testing.T, playout bool) *Peer {
	t.Helper()

	peer, err := New(Config{H264Profile: ProfileConstrainedBaseline}, Handlers{}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(peer.Close)

	offer, err := peer.Offer()
	require.NoError(t, err)
	require.NoError(t, peer.SetAnswer(answer(t, offer, playout)))

	return peer
}

var frame = []byte{0x80, 96, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0x65, 0x88}

func playoutOf(t *testing.T, packet *rtp.Packet) (rtp.PlayoutDelayExtension, bool) {
	t.Helper()

	for _, id := range packet.GetExtensionIDs() {
		var ext rtp.PlayoutDelayExtension
		if ext.Unmarshal(packet.GetExtension(id)) == nil && len(packet.GetExtension(id)) == 3 {
			return ext, true
		}
	}

	return rtp.PlayoutDelayExtension{}, false
}

// "fast" asks the browser for no buffer through the packets themselves: WebKit gives the page
// no say over it. "smooth" gives the browser back its own (libwebrtc's 0..10 s).
func TestPeer_TellsTheBrowserItsBufferInThePackets(t *testing.T) {
	t.Parallel()

	peer := connected(t, true)

	packet, err := peer.videoPacket(frame)
	require.NoError(t, err)
	_, has := playoutOf(t, packet)
	assert.False(t, has, "nothing is said until the player chooses")

	peer.handleInput([]byte(`{"type":"latency","mode":"fast"}`))
	packet, err = peer.videoPacket(frame)
	require.NoError(t, err)
	ext, has := playoutOf(t, packet)
	require.True(t, has)
	assert.Equal(t, rtp.PlayoutDelayExtension{MinDelay: 0, MaxDelay: 0}, ext)
	assert.Equal(t, frame[12:], packet.Payload)

	// WebKit shows no frame whose render time libwebrtc leaves at zero, which it does for any
	// min 0 and max up to 500 ms (60 frames decoded, the picture still). A
	// buffer of exactly the given milliseconds keeps the render times.
	peer.handleInput([]byte(`{"type":"latency","mode":"fast","ms":20}`))
	packet, err = peer.videoPacket(frame)
	require.NoError(t, err)
	ext, has = playoutOf(t, packet)
	require.True(t, has)
	assert.Equal(t, rtp.PlayoutDelayExtension{MinDelay: 2, MaxDelay: 2}, ext)

	peer.handleInput([]byte(`{"type":"latency","mode":"fast","ms":99999}`))
	packet, err = peer.videoPacket(frame)
	require.NoError(t, err)
	ext, _ = playoutOf(t, packet)
	assert.Equal(t, rtp.PlayoutDelayExtension{MinDelay: 50, MaxDelay: 50}, ext, "no more than half a second")

	// Smooth with a buffer is pinned as fast is: a buffer WebKit chooses itself shows frames,
	// but the page keeps the whole delay within 100 ms.
	peer.handleInput([]byte(`{"type":"latency","mode":"smooth","ms":70}`))
	packet, err = peer.videoPacket(frame)
	require.NoError(t, err)
	ext, _ = playoutOf(t, packet)
	assert.Equal(t, rtp.PlayoutDelayExtension{MinDelay: 7, MaxDelay: 7}, ext)

	peer.handleInput([]byte(`{"type":"latency","mode":"smooth"}`))
	packet, err = peer.videoPacket(frame)
	require.NoError(t, err)
	ext, has = playoutOf(t, packet)
	require.True(t, has)
	assert.Equal(t, rtp.PlayoutDelayExtension{MinDelay: 0, MaxDelay: 1000}, ext)
}

func TestPeer_SaysNoBufferToABrowserWithoutTheExtension(t *testing.T) {
	t.Parallel()

	peer := connected(t, false)
	peer.handleInput([]byte(`{"type":"latency","mode":"fast"}`))
	packet, err := peer.videoPacket(frame)
	require.NoError(t, err)
	_, has := playoutOf(t, packet)
	assert.False(t, has)
}

// The choice is the peer's own: it does not reach the session as input.
func TestPeer_KeepsTheLatencyChoiceFromTheInput(t *testing.T) {
	t.Parallel()

	var got [][]byte

	peer, err := New(Config{H264Profile: ProfileConstrainedBaseline},
		Handlers{OnInput: func(data []byte) { got = append(got, data) }}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(peer.Close)

	peer.handleInput([]byte(`{"type":"latency","mode":"fast"}`))
	peer.handleInput([]byte{1, 2, 3})
	assert.Equal(t, [][]byte{{1, 2, 3}}, got)
}

// The pad's state goes on a channel that neither waits for order nor sends again: each message
// is the whole state, and a lost one is overtaken by the next within 4 ms. On the reliable
// input channel a lost packet held every later press back for a round trip.
func TestPeer_HasAPadChannelThatDoesNotWait(t *testing.T) {
	t.Parallel()

	peer, err := New(Config{H264Profile: ProfileConstrainedBaseline}, Handlers{}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(peer.Close)

	require.NotNil(t, peer.pad)
	assert.Equal(t, padChannelLabel, peer.pad.Label())
	assert.False(t, peer.pad.Ordered())
	require.NotNil(t, peer.pad.MaxRetransmits())
	assert.Equal(t, uint16(0), *peer.pad.MaxRetransmits())
}
