package wrtc_test

import (
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// browser answers the station's offer as a browser that takes the given video codecs does.
func browser(t *testing.T, offer string, codecs ...webrtc.RTPCodecCapability) string {
	t.Helper()

	media := &webrtc.MediaEngine{}
	for i, codec := range codecs {
		require.NoError(t, media.RegisterCodec(webrtc.RTPCodecParameters{
			RTPCodecCapability: codec, PayloadType: webrtc.PayloadType(100 + i),
		}, webrtc.RTPCodecTypeVideo))
	}

	require.NoError(t, media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2},
		PayloadType:        111,
	}, webrtc.RTPCodecTypeAudio))
	pc, err := webrtc.NewAPI(webrtc.WithMediaEngine(media)).NewPeerConnection(webrtc.Configuration{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = pc.Close() })
	require.NoError(t, pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}))
	answer, err := pc.CreateAnswer(nil)
	require.NoError(t, err)
	require.NoError(t, pc.SetLocalDescription(answer))

	return answer.SDP
}

// first moves the payload type of the codec to the front of the answer's video line, as a
// browser does whose page set its codec preferences.
func first(t *testing.T, answer, codec string) string {
	t.Helper()

	line := regexp.MustCompile(`(?m)^(m=video \S+ \S+) (.*)$`).FindStringSubmatch(answer)
	require.NotNil(t, line)

	pt := regexp.MustCompile(`(?m)^a=rtpmap:(\d+) ` + codec + `/`).FindStringSubmatch(answer)
	require.NotNil(t, pt)

	order := []string{pt[1]}
	for p := range strings.FieldsSeq(line[2]) {
		if p != pt[1] {
			order = append(order, p)
		}
	}

	return strings.Replace(answer, line[0], line[1]+" "+strings.Join(order, " "), 1)
}

// A browser that takes H.265 gets it; one that does not, or a station that does not offer
// it, gets H.264. AV1 only goes to a browser that puts it first.
func TestPeer_ChoosesTheCodecTheBrowserTakes(t *testing.T) {
	t.Parallel()

	h264 := webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
		SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
	}
	h265 := webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeH265, ClockRate: 90000,
		SDPFmtpLine: "level-id=93;profile-id=1;tier-flag=0;tx-mode=SRST",
	}
	h265Level180 := h265
	h265Level180.SDPFmtpLine = "level-id=180;profile-id=1;tier-flag=0;tx-mode=SRST"
	av1 := webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeAV1, ClockRate: 90000, SDPFmtpLine: "level-idx=5;profile=0;tier=0",
	}

	for name, tc := range map[string]struct {
		offerH265 bool
		takes     []webrtc.RTPCodecCapability
		// first: the codec the page put first in the answer; "" for the offer's order.
		first string
		want  string
	}{
		"takes both":               {true, []webrtc.RTPCodecCapability{h264, h265}, "", wrtc.CodecH265},
		"another level":            {true, []webrtc.RTPCodecCapability{h264, h265Level180}, "", wrtc.CodecH265},
		"takes H.264 only":         {true, []webrtc.RTPCodecCapability{h264}, "", wrtc.CodecH264},
		"station without it":       {false, []webrtc.RTPCodecCapability{h264, h265}, "", wrtc.CodecH264},
		"puts AV1 first":           {true, []webrtc.RTPCodecCapability{h265, h264, av1}, "AV1", wrtc.CodecAV1},
		"takes AV1 too":            {true, []webrtc.RTPCodecCapability{h265, h264, av1}, "", wrtc.CodecH265},
		"takes AV1 and H.264 only": {false, []webrtc.RTPCodecCapability{h264, av1}, "", wrtc.CodecH264},
		"puts H.264 first":         {true, []webrtc.RTPCodecCapability{h265, h264, av1}, "H264", wrtc.CodecH265},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var chosen string

			peer, err := wrtc.New(wrtc.Config{H264Profile: wrtc.ProfileConstrainedBaseline, H265: tc.offerH265, AV1: true},
				wrtc.Handlers{OnCodec: func(codec string) { chosen = codec }},
				slog.New(slog.DiscardHandler))
			require.NoError(t, err)

			defer peer.Close()

			offer, err := peer.Offer()
			require.NoError(t, err)

			answer := browser(t, offer, tc.takes...)
			if tc.first != "" {
				answer = first(t, answer, tc.first)
			}

			require.NoError(t, peer.SetAnswer(answer))
			assert.Equal(t, tc.want, chosen)
			// The packets of the chosen codec go out on the track without an error.
			assert.NoError(t, peer.WriteVideo([]byte{0x80, 97, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0x40, 0x01}))
		})
	}
}
