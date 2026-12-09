package streaming_test

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testSession = "session-1"
	waitFor     = 10 * time.Second
	tick        = 10 * time.Millisecond
)

// udpMedia is a session media source backed by real loopback sockets, read the way
// the listener group of the station reads them.
type udpMedia struct {
	video *net.UDPConn
	audio *net.UDPConn
}

func newUDPMedia(t *testing.T) *udpMedia {
	t.Helper()

	listen := func() *net.UDPConn {
		conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })

		return conn
	}

	return &udpMedia{video: listen(), audio: listen()}
}

func (m *udpMedia) StreamVideoData(ctx context.Context, n int) <-chan []byte {
	return readPackets(ctx, m.video, n)
}

func (m *udpMedia) StreamAudioData(ctx context.Context, n int) <-chan []byte {
	return readPackets(ctx, m.audio, n)
}

func readPackets(ctx context.Context, conn *net.UDPConn, n int) <-chan []byte {
	out := make(chan []byte, n)
	go func() {
		defer close(out)

		buf := make([]byte, 1500)

		for ctx.Err() == nil {
			_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))

			size, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}

			packet := append([]byte(nil), buf[:size]...)
			select {
			case out <- packet:
			case <-ctx.Done():
			}
		}
	}()

	return out
}

// sendRTP keeps sending packets with the given payload type to the socket until stopped.
func sendRTP(t *testing.T, to *net.UDPConn, payloadType uint8, payload []byte) (stop func()) {
	t.Helper()

	conn, err := net.DialUDP("udp", nil, to.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer conn.Close()

		for seq := uint16(0); ctx.Err() == nil; seq++ {
			packet := rtp.Packet{
				Header:  rtp.Header{Version: 2, PayloadType: payloadType, SequenceNumber: seq, Timestamp: uint32(seq) * 3000, SSRC: 42},
				Payload: payload,
			}

			raw, err := packet.Marshal()
			if err != nil {
				return
			}

			_, _ = conn.Write(raw)

			time.Sleep(5 * time.Millisecond)
		}
	}()

	return func() { cancel(); <-done }
}

// signalRecorder collects what the station sends to the player.
type signalRecorder struct {
	mu      sync.Mutex
	signals []streaming.Signal
}

func (r *signalRecorder) SendSignal(signal streaming.Signal) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.signals = append(r.signals, signal)
}

func (r *signalRecorder) ofType(signalType streaming.SignalType) []streaming.Signal {
	r.mu.Lock()
	defer r.mu.Unlock()

	var out []streaming.Signal

	for _, signal := range r.signals {
		if signal.Type == signalType {
			out = append(out, signal)
		}
	}

	return out
}

// player is the browser side of the connection, built on pion.
type player struct {
	conn *webrtc.PeerConnection

	mu      sync.Mutex
	packets map[webrtc.RTPCodecType]int
	codecs  map[webrtc.RTPCodecType]string
	input   *webrtc.DataChannel
}

func newPlayer(t *testing.T) *player {
	t.Helper()

	settings := webrtc.SettingEngine{}
	settings.SetIncludeLoopbackCandidate(true)

	media := &webrtc.MediaEngine{}
	require.NoError(t, media.RegisterDefaultCodecs())

	conn, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings), webrtc.WithMediaEngine(media)).
		NewPeerConnection(webrtc.Configuration{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	p := &player{
		conn:    conn,
		packets: make(map[webrtc.RTPCodecType]int),
		codecs:  make(map[webrtc.RTPCodecType]string),
	}
	conn.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		p.mu.Lock()
		p.codecs[track.Kind()] = track.Codec().MimeType
		p.mu.Unlock()

		for {
			if _, _, err := track.ReadRTP(); err != nil {
				return
			}

			p.mu.Lock()
			p.packets[track.Kind()]++
			p.mu.Unlock()
		}
	})
	conn.OnDataChannel(func(channel *webrtc.DataChannel) {
		// The station offers the identity and keys channels too.
		if channel.Label() != "input" {
			return
		}

		channel.OnOpen(func() {
			p.mu.Lock()
			p.input = channel
			p.mu.Unlock()
		})
	})

	return p
}

func (p *player) received(kind webrtc.RTPCodecType) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.packets[kind]
}

func (p *player) inputChannel() *webrtc.DataChannel {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.input
}

// connect plays the player's part of the signaling against the service.
func connect(t *testing.T, svc *streaming.Service, sink *signalRecorder, p *player) {
	t.Helper()

	require.Eventually(t, func() bool { return len(sink.ofType(streaming.SignalGatheringComplete)) == 1 }, waitFor, tick)

	offers := sink.ofType(streaming.SignalOffer)
	require.Len(t, offers, 1)

	require.NoError(t, p.conn.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offers[0].SDP}))

	for _, candidate := range sink.ofType(streaming.SignalCandidate) {
		mid, index := candidate.SDPMid, candidate.SDPMLineIndex
		require.NoError(t, p.conn.AddICECandidate(webrtc.ICECandidateInit{
			Candidate: candidate.Candidate, SDPMid: &mid, SDPMLineIndex: &index,
		}))
	}

	answer, err := p.conn.CreateAnswer(nil)
	require.NoError(t, err)

	gathered := webrtc.GatheringCompletePromise(p.conn)
	require.NoError(t, p.conn.SetLocalDescription(answer))
	<-gathered

	require.NoError(t, svc.HandleSignal(streaming.Signal{
		SessionID: testSession,
		Type:      streaming.SignalAnswer,
		SDP:       p.conn.LocalDescription().SDP,
	}))
}

func newService() *streaming.Service {
	// No STUN servers: the test must not depend on the network.
	return streaming.NewService(slog.New(slog.DiscardHandler), streaming.Config{H264Profile: "constrained-baseline", IncludeLoopback: true})
}

func TestService_StreamsSessionRTPToThePlayerAndInputBack(t *testing.T) {
	t.Parallel()

	svc := newService()
	media := newUDPMedia(t)
	sink := &signalRecorder{}
	p := newPlayer(t)

	inputs := make(chan []byte, 1)

	require.NoError(t, svc.Start(context.Background(), streaming.StartParams{
		SessionID: testSession,
		Media:     media,
		OnInput:   func(_ context.Context, data []byte) { inputs <- data },
		Sink:      sink,
	}))
	t.Cleanup(func() { svc.Stop(testSession) })

	// Payload types differ from the negotiated ones on purpose: the track rewrites them.
	t.Cleanup(sendRTP(t, media.video, 96, []byte{0x65, 0x88, 0x84}))
	t.Cleanup(sendRTP(t, media.audio, 111, []byte{0xfc, 0xff, 0xfe}))

	connect(t, svc, sink, p)

	require.Eventually(t, func() bool { return p.received(webrtc.RTPCodecTypeVideo) > 10 }, waitFor, tick,
		"video packets must reach the player")
	require.Eventually(t, func() bool { return p.received(webrtc.RTPCodecTypeAudio) > 10 }, waitFor, tick,
		"audio packets must reach the player")

	p.mu.Lock()
	assert.Equal(t, webrtc.MimeTypeH264, p.codecs[webrtc.RTPCodecTypeVideo])
	assert.Equal(t, webrtc.MimeTypeOpus, p.codecs[webrtc.RTPCodecTypeAudio])
	p.mu.Unlock()

	require.Eventually(t, func() bool { return p.inputChannel() != nil }, waitFor, tick)
	require.NoError(t, p.inputChannel().Send([]byte(`{"btn0":1}`)))

	select {
	case data := <-inputs:
		assert.JSONEq(t, `{"btn0":1}`, string(data))
	case <-time.After(waitFor):
		t.Fatal("input message did not reach the session")
	}
}

func TestService_StopEndsTheStreamAndFreesTheSession(t *testing.T) {
	t.Parallel()

	svc := newService()
	media := newUDPMedia(t)
	sink := &signalRecorder{}

	params := streaming.StartParams{SessionID: testSession, Media: media, Sink: sink}
	require.NoError(t, svc.Start(context.Background(), params))
	require.ErrorIs(t, svc.Start(context.Background(), params), streaming.ErrStreamExists)

	svc.Stop(testSession)

	assert.False(t, svc.Active(testSession))
	require.ErrorIs(t, svc.HandleSignal(streaming.Signal{SessionID: testSession, Type: streaming.SignalAnswer}),
		streaming.ErrStreamNotFound)

	// The session can be streamed again, and stopping twice is harmless.
	require.NoError(t, svc.Start(context.Background(), params))
	svc.Stop(testSession)
	svc.Stop(testSession)
}

func TestService_StreamIsDroppedWhenThePlayerLeaves(t *testing.T) {
	t.Parallel()

	svc := newService()
	media := newUDPMedia(t)
	sink := &signalRecorder{}
	p := newPlayer(t)

	require.NoError(t, svc.Start(context.Background(), streaming.StartParams{
		SessionID: testSession, Media: media, Sink: sink,
	}))
	t.Cleanup(func() { svc.Stop(testSession) })
	t.Cleanup(sendRTP(t, media.video, 96, []byte{0x65}))

	connect(t, svc, sink, p)
	require.Eventually(t, func() bool { return p.received(webrtc.RTPCodecTypeVideo) > 0 }, waitFor, tick)

	require.NoError(t, p.conn.Close())

	require.Eventually(t, func() bool { return !svc.Active(testSession) }, 40*time.Second, 50*time.Millisecond,
		"a stream without a player must not be kept")
}

func TestService_RejectsUnsupportedSignals(t *testing.T) {
	t.Parallel()

	svc := newService()
	media := newUDPMedia(t)

	require.NoError(t, svc.Start(context.Background(), streaming.StartParams{
		SessionID: testSession, Media: media, Sink: &signalRecorder{},
	}))
	t.Cleanup(func() { svc.Stop(testSession) })

	// The station is the offerer; an offer from the player is not part of the protocol.
	err := svc.HandleSignal(streaming.Signal{SessionID: testSession, Type: streaming.SignalOffer, SDP: "v=0"})
	require.ErrorIs(t, err, streaming.ErrInvalidSignal)
}
