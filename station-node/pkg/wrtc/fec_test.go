package wrtc

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answerFEC answers as a browser that takes H.264 and, if asked, FlexFEC-03.
func answerFEC(t *testing.T, offer string, fec bool) string {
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

	if fec {
		require.NoError(t, media.RegisterCodec(webrtc.RTPCodecParameters{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeFlexFEC03, ClockRate: 90000, SDPFmtpLine: "repair-window=10000000"},
			PayloadType:        120,
		}, webrtc.RTPCodecTypeVideo))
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

// FlexFEC lets the browser rebuild a lost packet without asking for it again: with a buffer of
// a round trip and a half a lost packet waits for its resend, and a smaller one freezes.
func TestPeer_OffersFlexFECWhenAsked(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		fec     FEC
		browser bool
		offered bool
		taken   bool
	}{
		"off":                {FEC{}, true, false, false},
		"browser takes it":   {FEC{Media: 10, Repair: 1}, true, true, true},
		"browser without it": {FEC{Media: 10, Repair: 1}, false, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			peer, err := New(Config{H264Profile: ProfileConstrainedBaseline, FEC: tc.fec}, Handlers{}, slog.New(slog.DiscardHandler))
			require.NoError(t, err)
			t.Cleanup(peer.Close)

			offer, err := peer.Offer()
			require.NoError(t, err)
			assert.Equal(t, tc.offered, strings.Contains(offer, "flexfec-03/90000"))
			require.NoError(t, peer.SetAnswer(answerFEC(t, offer, tc.browser)))
			assert.Equal(t, tc.taken, peer.fecTaken())
		})
	}
}
