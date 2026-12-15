package wrtc_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The browser's nonce comes back signed with the station's identity key over both ends' DTLS
// fingerprints, which the browser reads from the offer and its own answer.
func TestPeer_SignsTheBrowsersHandshake(t *testing.T) {
	t.Parallel()

	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	text, err := wrtc.NewCertificate()
	require.NoError(t, err)
	cert, err := wrtc.LoadCertificate(text)
	require.NoError(t, err)

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = pc.Close() })

	peer, err := wrtc.New(wrtc.Config{
		H264Profile: wrtc.ProfileConstrainedBaseline, IncludeLoopback: true, Certificate: cert, Identity: key,
	}, wrtc.Handlers{
		OnCandidate: func(c wrtc.Candidate) {
			mid := c.SDPMid
			_ = pc.AddICECandidate(webrtc.ICECandidateInit{Candidate: c.Candidate, SDPMid: &mid, SDPMLineIndex: &c.SDPMLineIndex})
		},
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(peer.Close)

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}

		init := c.ToJSON()
		_ = peer.AddCandidate(wrtc.Candidate{Candidate: init.Candidate, SDPMid: *init.SDPMid, SDPMLineIndex: *init.SDPMLineIndex})
	})

	nonce := base64.StdEncoding.EncodeToString(make([]byte, 32))
	replies := make(chan string, 1)

	pc.OnDataChannel(func(ch *webrtc.DataChannel) {
		if ch.Label() != "identity" {
			return
		}

		ch.OnOpen(func() { _ = ch.SendText(`{"nonce":"` + nonce + `"}`) })
		ch.OnMessage(func(msg webrtc.DataChannelMessage) { replies <- string(msg.Data) })
	})

	offer, err := peer.Offer()
	require.NoError(t, err)
	require.NoError(t, pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}))
	answer, err := pc.CreateAnswer(nil)
	require.NoError(t, err)
	require.NoError(t, pc.SetLocalDescription(answer))
	require.NoError(t, peer.SetAnswer(answer.SDP))

	var reply string
	select {
	case reply = <-replies:
	case <-time.After(10 * time.Second):
		t.Fatal("no handshake reply")
	}

	var signed struct{ Signature string }
	require.NoError(t, json.Unmarshal([]byte(reply), &signed))
	sig, err := base64.StdEncoding.DecodeString(signed.Signature)
	require.NoError(t, err)

	stationPrint, err := wrtc.Fingerprint(cert)
	require.NoError(t, err)
	assert.Equal(t, stationPrint, wrtc.SDPFingerprint(offer))

	message := wrtc.HandshakeMessage(nonce, wrtc.SDPFingerprint(offer), wrtc.SDPFingerprint(answer.SDP))
	assert.True(t, ed25519.Verify(pub, message, sig), "the signature covers the nonce and both fingerprints")

	other := wrtc.HandshakeMessage(nonce, wrtc.SDPFingerprint(offer), "sha-256 "+strings.Repeat("00:", 31)+"00")
	assert.False(t, ed25519.Verify(pub, other, sig), "and not another browser's connection")
}
