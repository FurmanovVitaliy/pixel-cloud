package streaming

import (
	"context"
	"crypto/ed25519"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/pion/webrtc/v4"
)

// rtpQueueSize is how many packets may wait between the UDP reader and the peer.
const rtpQueueSize = 512

// Errors returned by the streaming service.
var (
	ErrStreamExists   = apperror.New("streaming-service", "STR-001", "stream already exists")
	ErrStreamNotFound = apperror.New("streaming-service", "STR-002", "stream not found")
	ErrPeerFailed     = apperror.New("streaming-service", "STR-003", "failed to prepare peer connection")
	ErrInvalidSignal  = apperror.New("streaming-service", "STR-004", "unsupported signaling message")
)

// SignalType is the signal type.
type SignalType string

// Signal types.
const (
	SignalOffer     SignalType = "OFFER"
	SignalAnswer    SignalType = "ANSWER"
	SignalCandidate SignalType = "CANDIDATE"
	// SignalGatheringComplete is local only: the station has no more candidates to send.
	SignalGatheringComplete SignalType = "GATHERING_COMPLETE"
)

// Signal is one signaling message of a session, in either direction.
type Signal struct {
	SessionID     string
	Type          SignalType
	SDP           string
	Candidate     string
	SDPMid        string
	SDPMLineIndex uint16
}

// SignalSink receives the signals the station produces. It is called from several
// goroutines and must not block.
type SignalSink interface {
	SendSignal(signal Signal)
}

// Media is the RTP source of a session.
type Media interface {
	StreamVideoData(ctx context.Context, bufferSize int) <-chan []byte
	StreamAudioData(ctx context.Context, bufferSize int) <-chan []byte
}

// StartParams is the start params.
type StartParams struct {
	SessionID string
	Media     Media
	// OnInput receives the messages of the player's input channel.
	OnInput func(ctx context.Context, data []byte)
	Sink    SignalSink
	// OnConnected is called when the player's connection of this stream comes up.
	OnConnected func()
	// OnKeyframeRequest is called when the player's browser cannot go on without a key frame.
	OnKeyframeRequest func()
	// OnBrake is called with the bitrate, in kbit/s, to cut the encoder to at once: the path fell
	// under the stream (wrtc brake.go). It returns the bitrate it cut to, 0 when it did not cut.
	OnBrake func(kbps int) int
	// OnQueue is told the path's queue every 50-100 ms (wrtc brake.go).
	OnQueue func(queue time.Duration)
	// OnCodec is called with the video codec the player's browser took, before the stream
	// comes up (wrtc.CodecH264, wrtc.CodecH265 or wrtc.CodecAV1).
	OnCodec func(codec string)
	// OnEnded is called once after the stream of this Start has been torn down, for any
	// reason. It is not called when Start fails.
	OnEnded func()
	// OnKeysOpen is called when the player's keys channel opens, with the sender
	// of the station's messages on it; OnKeys receives the player's messages there.
	OnKeysOpen func(send func(data []byte) error)
	OnKeys     func(data []byte)
	// OnPadOpen is called when the player's pad channel opens, with the sender of the
	// station's messages on it.
	OnPadOpen func(send func(data []byte) error)
	// OnAudioIn receives the RTP packets of the player's microphone.
	OnAudioIn func(packet []byte)
}

// Config is the config.
type Config struct {
	// H264Profile is the profile the session container encodes video with.
	H264Profile string
	// H265 offers H.265 besides H.264.
	H265 bool
	// AV1 offers AV1 last, for a browser that answers with it alone.
	AV1 bool
	// FEC is the FlexFEC-03 beside the video.
	FEC             wrtc.FEC
	ICEServers      []string
	IncludeLoopback bool
	// PortMin and PortMax are the UDP ports of the connections; zero PortMax means any.
	PortMin, PortMax uint16
	// PortGuesses is how many next ports the station announces after its outside address.
	PortGuesses int
	// Certificate is the station's persistent DTLS certificate; nil means one per connection.
	Certificate *webrtc.Certificate
	// Identity is the station's identity key for the handshake; nil means none.
	Identity ed25519.PrivateKey
}

type stream struct {
	peer    *wrtc.Peer
	cancel  context.CancelFunc
	done    chan struct{}
	onEnded func()
}

// Service owns the WebRTC connections of the running sessions, one per session.
type Service struct {
	log *slog.Logger
	cfg Config

	mu      sync.Mutex
	streams map[string]*stream
	// h265 and av1 are the codecs offered besides H.264: the config's, less those the session
	// image does not encode (KeepCodecs).
	h265, av1 bool
}

// NewService creates a service.
func NewService(log *slog.Logger, cfg Config) *Service {
	return &Service{
		log: log.With(slog.String("component", "streaming")), cfg: cfg, streams: make(map[string]*stream),
		h265: cfg.H265, av1: cfg.AV1,
	}
}

// KeepCodecs offers, from the next stream on, only those of the config's codecs that are among
// codecs (wrtc.CodecH265, wrtc.CodecAV1): the ones the session image encodes. H.264 is always
// offered.
func (s *Service) KeepCodecs(codecs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.h265 = s.cfg.H265 && slices.Contains(codecs, wrtc.CodecH265)
	s.av1 = s.cfg.AV1 && slices.Contains(codecs, wrtc.CodecAV1)
}

// Start creates the peer connection of a session, starts forwarding its RTP and sends
// the offer to the sink. Candidates and the end of gathering follow asynchronously.
func (s *Service) Start(ctx context.Context, params StartParams) error {
	const op = "streaming.Service.Start"

	log := s.log.With("op", op, "session_id", params.SessionID)

	// The stream outlives the request that started it.
	streamCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	st := &stream{cancel: cancel, done: make(chan struct{}), onEnded: params.OnEnded}

	s.mu.Lock()
	if _, exists := s.streams[params.SessionID]; exists {
		s.mu.Unlock()
		cancel()

		return ErrStreamExists.WithFields(apperror.ErrorFields{"session_id": params.SessionID})
	}

	s.streams[params.SessionID] = st
	h265, av1 := s.h265, s.av1
	s.mu.Unlock()

	// Gathering starts with the offer, so its candidates may be ready before the offer
	// is sent; the gate holds them back until then.
	gate := &offerGate{sink: params.Sink}

	peer, err := wrtc.New(wrtc.Config{
		H264Profile:     s.cfg.H264Profile,
		H265:            h265,
		AV1:             av1,
		FEC:             s.cfg.FEC,
		ICEServers:      s.cfg.ICEServers,
		IncludeLoopback: s.cfg.IncludeLoopback,
		PortMin:         s.cfg.PortMin,
		PortMax:         s.cfg.PortMax,
		PortGuesses:     s.cfg.PortGuesses,
		Certificate:     s.cfg.Certificate,
		Identity:        s.cfg.Identity,
	}, wrtc.Handlers{
		OnCandidate: func(c wrtc.Candidate) {
			gate.SendSignal(Signal{
				SessionID:     params.SessionID,
				Type:          SignalCandidate,
				Candidate:     c.Candidate,
				SDPMid:        c.SDPMid,
				SDPMLineIndex: c.SDPMLineIndex,
			})
		},
		OnGatheringComplete: func() {
			gate.SendSignal(Signal{SessionID: params.SessionID, Type: SignalGatheringComplete})
		},
		OnInput: func(data []byte) {
			if params.OnInput != nil {
				params.OnInput(streamCtx, data)
			}
		},
		OnConnected: func() {
			log.InfoContext(ctx, "player connected")

			if params.OnConnected != nil {
				params.OnConnected()
			}
		},
		OnKeyframeRequest: params.OnKeyframeRequest,
		OnBrake:           params.OnBrake,
		OnQueue:           params.OnQueue,
		OnKeysOpen:        params.OnKeysOpen,
		OnKeys:            params.OnKeys,
		OnPadOpen:         params.OnPadOpen,
		OnAudioIn:         params.OnAudioIn,
		OnCodec: func(codec string) {
			log.InfoContext(ctx, "video codec chosen", "codec", codec)

			if params.OnCodec != nil {
				params.OnCodec(codec)
			}
		},
		OnClosed: func() {
			log.InfoContext(ctx, "player connection closed")
			// Called from a pion goroutine, so it must not wait here. Only this very
			// stream is stopped: the session may have a newer one by then.
			go s.stop(params.SessionID, st)
		},
	}, log)
	if err != nil {
		s.remove(params.SessionID, st)
		cancel()

		return apperror.Wrap(err, ErrPeerFailed)
	}

	s.mu.Lock()

	stillRegistered := s.streams[params.SessionID] == st
	if stillRegistered {
		st.peer = peer
	}
	s.mu.Unlock()

	if !stillRegistered { //coverage:ignore a stop racing the peer's creation
		// Stopped while the peer was being created.
		cancel()
		peer.Close()

		return ErrStreamNotFound.WithFields(apperror.ErrorFields{"session_id": params.SessionID})
	}

	offer, err := peer.Offer()
	if err != nil { //coverage:ignore a peer pion has just made makes its offer
		s.remove(params.SessionID, st)
		cancel()
		peer.Close()
		close(st.done)

		return apperror.Wrap(err, ErrPeerFailed)
	}

	go forward(streamCtx, st.done, peer, params.Media)

	gate.Open(Signal{SessionID: params.SessionID, Type: SignalOffer, SDP: offer})
	log.InfoContext(ctx, "stream started, offer sent")

	return nil
}

// offerGate passes signals to the sink only after the offer, keeping their order.
type offerGate struct {
	sink SignalSink

	mu      sync.Mutex
	open    bool
	pending []Signal
}

// SendSignal sends the signal, or holds it until the offer has been sent.
func (g *offerGate) SendSignal(signal Signal) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.open {
		g.pending = append(g.pending, signal)
		return
	}

	g.sink.SendSignal(signal)
}

// Open sends the offer, then the signals held back before it.
func (g *offerGate) Open(offer Signal) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.sink.SendSignal(offer)

	for _, signal := range g.pending {
		g.sink.SendSignal(signal)
	}

	g.pending = nil
	g.open = true
}

// HandleSignal applies an answer or a candidate that came from the player.
func (s *Service) HandleSignal(signal Signal) error {
	s.mu.Lock()

	var peer *wrtc.Peer
	if st, exists := s.streams[signal.SessionID]; exists {
		peer = st.peer
	}
	s.mu.Unlock()

	if peer == nil {
		return ErrStreamNotFound.WithFields(apperror.ErrorFields{"session_id": signal.SessionID})
	}

	switch signal.Type {
	case SignalAnswer:
		return peer.SetAnswer(signal.SDP)
	case SignalCandidate:
		return peer.AddCandidate(wrtc.Candidate{
			Candidate:     signal.Candidate,
			SDPMid:        signal.SDPMid,
			SDPMLineIndex: signal.SDPMLineIndex,
		})
	default:
		return ErrInvalidSignal.WithFields(apperror.ErrorFields{"type": string(signal.Type)})
	}
}

// Stop closes the connection of a session and waits until its media is no longer read.
// Stopping a session without a stream is not an error.
func (s *Service) Stop(sessionID string) {
	s.mu.Lock()
	st := s.streams[sessionID]
	s.mu.Unlock()

	if st != nil {
		s.stop(sessionID, st)
	}
}

// stop tears one stream down, unless another caller already did.
func (s *Service) stop(sessionID string, st *stream) {
	s.mu.Lock()

	owned := s.streams[sessionID] == st
	if owned {
		delete(s.streams, sessionID)
	}

	peer := st.peer
	s.mu.Unlock()

	if peer == nil { //coverage:ignore a stop racing Start
		// Start has not attached the peer yet; it notices the removal and cleans up.
		st.cancel()
		return
	}

	if owned {
		st.cancel()
		peer.Close()
	}
	// Also when somebody else is stopping it: Stop promises that the media is not read.
	<-st.done

	if owned && st.onEnded != nil {
		st.onEnded()
	}
}

// Active reports whether the session has a stream.
func (s *Service) Active(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, exists := s.streams[sessionID]

	return exists
}

func (s *Service) remove(sessionID string, st *stream) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.streams[sessionID] == st {
		delete(s.streams, sessionID)
	}
}

// forward passes RTP packets to the peer as they are until the stream is canceled.
// Write errors are expected while the player is not connected yet.
func forward(ctx context.Context, done chan<- struct{}, peer *wrtc.Peer, media Media) {
	defer close(done)

	video := media.StreamVideoData(ctx, rtpQueueSize)
	audio := media.StreamAudioData(ctx, rtpQueueSize)

	for video != nil || audio != nil {
		select {
		case packet, ok := <-video:
			if !ok {
				video = nil
				continue
			}

			_ = peer.WriteVideo(packet)
		case packet, ok := <-audio:
			if !ok {
				audio = nil
				continue
			}

			_ = peer.WriteAudio(packet)
		}
	}
}
