package wrtc

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

const (
	inputChannelLabel = "input"
	// padChannelLabel carries the pad's whole state, unordered and never sent again.
	padChannelLabel = "pad"
	streamID        = "pixel-cloud"

	videoPayloadType = 96
	h265PayloadType  = 97
	av1PayloadType   = 98
	audioPayloadType = 111

	// Main profile. Without level-id: pion takes a codec whose parameters differ from its own
	// for another one and drops it, and every browser answers with a level of its own.
	h265Fmtp = "profile-id=1;tier-flag=0;tx-mode=SRST"

	// The parameters Chrome's WebView offers for AV1, so its answer matches exactly.
	av1Fmtp = "level-idx=5;profile=0;tier=0"

	opusFmtp = "minptime=10;useinbandfec=1"

	// pliParameter is the NACK feedback's parameter for a picture loss: the browser asks for a
	// key frame by it.
	pliParameter = "pli"

	// guessRelayWait is how long a relayed pair waits for a direct one when ports are guessed.
	guessRelayWait = 5 * time.Second
)

// H.264 profiles of the video track. The value is also the name the encoder uses.
const (
	// ProfileConstrainedBaseline is accepted by every browser.
	ProfileConstrainedBaseline = "constrained-baseline"
	// ProfileMain compresses better; Firefox does not accept it.
	ProfileMain = "main"
	// ProfileHigh compresses best; browsers with a software decoder do not accept it.
	ProfileHigh = "high"
)

// The level part is not enforced by browsers: level-asymmetry-allowed is set.
var h264ProfileLevelIDs = map[string]string{
	ProfileConstrainedBaseline: "42e01f",
	ProfileMain:                "4d001f",
	ProfileHigh:                "64001f",
}

// The video codecs the connection may carry.
const (
	CodecH264 = "h264"
	CodecH265 = "h265"
	CodecAV1  = "av1"
)

// Errors returned by the peer.
var (
	ErrClosed             = errors.New("peer connection is closed")
	ErrUnsupportedProfile = errors.New("unsupported H.264 profile")
)

// Config is the config.
type Config struct {
	// H264Profile must be the profile the video packets are encoded with; a browser
	// refuses the track when it does not accept the announced profile.
	H264Profile string
	// H265 offers H.265 besides H.264: a browser that takes it gets it, the rest H.264.
	H265 bool
	// AV1 offers AV1 last: only a browser that puts it first in its answer gets it — the TV app;
	// every other browser answers in the offer's order.
	AV1 bool
	// ICEServers are STUN/TURN URLs; empty means host candidates only.
	ICEServers []string
	// IncludeLoopback also gathers candidates on the loopback interface.
	IncludeLoopback bool
	// PortMin and PortMax are the UDP ports the connection may listen on, so a firewall can
	// open them; zero PortMax leaves the choice to the system.
	PortMin, PortMax uint16
	// PortGuesses announces, after each server-reflexive candidate, that many more with the
	// ports that follow it. A NAT that gives each new peer the next port opens one of them
	// when the station reaches the player, and the player's checks find it. Zero: none.
	PortGuesses int
	// Certificate is the station's persistent DTLS certificate, whose fingerprint the owner
	// signs; nil makes a new one for this connection.
	Certificate *webrtc.Certificate
	// FEC is the FlexFEC-03 sent beside the video; zero is none.
	FEC FEC
	// Identity is the station's identity key; with it the connection offers the handshake
	// channel the browser checks the station by. Nil offers none.
	Identity ed25519.PrivateKey
}

// Candidate is an ICE candidate in the form browsers exchange it.
type Candidate struct {
	Candidate     string
	SDPMid        string
	SDPMLineIndex uint16
}

// Handlers are called from pion goroutines and must not block.
type Handlers struct {
	OnCandidate         func(Candidate)
	OnGatheringComplete func()
	OnInput             func(data []byte)
	// OnConnected is called each time the connection with the remote side comes up.
	OnConnected func()
	// OnCodec is called with the codec the video goes in once the answer is known, CodecH264,
	// CodecH265 or CodecAV1; the packets written from then on must be of it.
	OnCodec func(codec string)
	// OnKeyframeRequest is called when the remote side reports a lost picture (PLI, FIR): it
	// shows nothing new until a key frame.
	OnKeyframeRequest func()
	// OnBrake is called with the bitrate, in kbit/s, to cut the encoder to at once: the path
	// fell under the stream (brake.go). It returns the bitrate it cut to, 0 when it did not cut.
	OnBrake func(kbps int) int
	// OnQueue is told the path's queue, as the browser's transport-wide feedback shows it, every
	// 50-100 ms (brake.go).
	OnQueue func(queue time.Duration)
	// OnClosed is called once when the connection has failed or was closed by the remote side.
	OnClosed func()
	// OnKeysOpen is called when the keys channel opens, with the sender of the
	// station's messages on it.
	OnKeysOpen func(send func(data []byte) error)
	// OnKeys receives the messages of the keys channel.
	OnKeys func(data []byte)
	// OnPadOpen is called when the pad channel opens, with the sender of the station's
	// messages on it: the game's rumble.
	OnPadOpen func(send func(data []byte) error)
	// OnAudioIn receives each RTP packet of the player's microphone, Opus; nil reads none.
	// The packet's buffer is reused after the call.
	OnAudioIn func(packet []byte)
}

// Peer is the peer.
type Peer struct {
	conn *webrtc.PeerConnection
	// video is the H.264 track until the answer takes H.265 or AV1.
	video       atomic.Pointer[webrtc.TrackLocalStaticRTP]
	videoSender *webrtc.RTPSender
	h265        bool
	av1         bool
	fec         FEC
	portGuesses int
	audio       *webrtc.TrackLocalStaticRTP
	handlers    Handlers
	// input is the input channel once made: the station tells the page its brake there.
	input *atomic.Pointer[webrtc.DataChannel]
	// playoutID is the id the answer gave the playout-delay extension, 0 without it; playout
	// is what the packets say of the player's buffer, nil until the player chooses.
	playoutID atomic.Uint32
	playout   atomic.Pointer[[]byte]
	pad       *webrtc.DataChannel
	log       *slog.Logger
	// resends counts the video as it leaves and what the browser asks again; done ends its log.
	resends *resends
	done    chan struct{}

	mu sync.Mutex
	// pending holds remote candidates that arrived before the answer.
	pending  []webrtc.ICECandidateInit
	answered bool
	closed   bool

	closedOnce  sync.Once
	resendsOnce sync.Once
	doneOnce    sync.Once
}

// New creates a WebRTC peer.
func New(cfg Config, handlers Handlers, log *slog.Logger) (*Peer, error) {
	counts := &resends{mend: handlers.OnKeyframeRequest}
	input := &atomic.Pointer[webrtc.DataChannel]{}
	brakes := newBrake(func(kbps int) {
		log.Info("the station's brake", slog.Int("kbps", kbps))

		if handlers.OnBrake != nil {
			if kbps = handlers.OnBrake(kbps); kbps == 0 {
				return
			}
		}

		// The page is told, so its regulator cuts there too: under the brake its frames come on
		// time, it does not see the fall, and it kept asking 6 Mbit/s of a path of 3 (bench
		// 2026-12-17, cliff).
		if ch := input.Load(); ch != nil && ch.ReadyState() == webrtc.DataChannelStateOpen {
			_ = ch.SendText(brakeMessage(kbps))
		}
	})
	brakes.queue = handlers.OnQueue
	brakes.keys = &counts.arrival
	brakes.clear = func(now time.Time) {
		if counts.pathClear(now) {
			log.Info("the station asks a key frame on a clear path")
		}
	}

	api, err := newAPI(cfg, counts, brakes)
	if err != nil {
		return nil, err
	}

	iceServers := make([]webrtc.ICEServer, 0, len(cfg.ICEServers))
	for _, url := range cfg.ICEServers {
		iceServers = append(iceServers, webrtc.ICEServer{URLs: []string{url}})
	}

	conf := webrtc.Configuration{ICEServers: iceServers}
	if cfg.Certificate != nil {
		conf.Certificates = []webrtc.Certificate{*cfg.Certificate}
	}

	conn, err := api.NewPeerConnection(conf)
	if err != nil {
		return nil, fmt.Errorf("create peer connection: %w", err)
	}

	p := &Peer{
		conn: conn, handlers: handlers, log: log, h265: cfg.H265, av1: cfg.AV1, fec: cfg.FEC, portGuesses: cfg.PortGuesses,
		resends: counts, done: make(chan struct{}), input: input,
	}
	if err := p.setup(cfg.H264Profile, cfg.Identity); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return p, nil
}

func newAPI(cfg Config, counts *resends, brakes *brake) (*webrtc.API, error) {
	video, err := videoCapability(cfg.H264Profile)
	if err != nil {
		return nil, err
	}

	media := &webrtc.MediaEngine{}
	// Offered first: a browser that takes both prefers it.
	if cfg.H265 {
		if err := media.RegisterCodec(webrtc.RTPCodecParameters{
			RTPCodecCapability: h265Capability(),
			PayloadType:        h265PayloadType,
		}, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, fmt.Errorf("register H.265: %w", err)
		}
	}

	if err := media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: video,
		PayloadType:        videoPayloadType,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, fmt.Errorf("register video codec: %w", err)
	}

	// Offered last: only a browser that puts it first in its answer takes it.
	if cfg.AV1 {
		if err := media.RegisterCodec(webrtc.RTPCodecParameters{
			RTPCodecCapability: av1Capability(),
			PayloadType:        av1PayloadType,
		}, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, fmt.Errorf("register AV1: %w", err)
		}
	}

	if err := media.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: audioCapability(),
		PayloadType:        audioPayloadType,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, fmt.Errorf("register audio codec: %w", err)
	}

	if err := media.RegisterHeaderExtension(
		webrtc.RTPHeaderExtensionCapability{URI: playoutDelayURI}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, fmt.Errorf("register playout delay: %w", err)
	}

	interceptors := &interceptor.Registry{}
	// The nearest to the network: the brake reads each packet's transport-wide sequence number,
	// given further out, and the browser's feedback on them tells it a path that fell (brake.go).
	interceptors.Add(brakeFactory{brake: brakes})
	// Then, so near the network: it counts the FlexFEC the others send.
	interceptors.Add(othersFactory{counts: counts})

	if err := configureFEC(cfg.FEC, media, interceptors); err != nil {
		return nil, err
	}

	// Outside FlexFEC: a packet carries its number before FlexFEC copies it to protect it — inside,
	// the browser mended a loss with a wrong packet and its decoder stopped at it for good (bench
	// 2026-11-30). FlexFEC's own packets carry none. Inside the NACK responder: each resend
	// goes with a new number, not its original's, so the feedback tells of each packet sent.
	sequencer, err := twcc.NewHeaderExtensionInterceptor()
	if err != nil {
		return nil, fmt.Errorf("transport-wide sequence numbers: %w", err)
	}

	interceptors.Add(sequencer)

	// Between FlexFEC and the NACK responder (registerInterceptors, the outer ones): a
	// resend held back here never reaches FlexFEC, which protects all it gets.
	interceptors.Add(resendsFactory{counts: counts})

	if err := registerInterceptors(media, interceptors); err != nil {
		return nil, fmt.Errorf("register interceptors: %w", err)
	}

	settings, settingsErr := settingEngine(cfg)
	if settingsErr != nil {
		return nil, settingsErr
	}

	return webrtc.NewAPI(
		webrtc.WithMediaEngine(media),
		webrtc.WithInterceptorRegistry(interceptors),
		webrtc.WithSettingEngine(*settings),
	), nil
}

// settingEngine sets how the connection gathers its candidates and takes the relay.
func settingEngine(cfg Config) (*webrtc.SettingEngine, error) {
	settings := &webrtc.SettingEngine{}
	settings.SetIncludeLoopbackCandidate(cfg.IncludeLoopback)

	network, netErr := newBufferedNet()
	if netErr != nil {
		return nil, netErr
	}

	settings.SetNet(network)

	if keep := physicalInterfaces("/sys/class/net"); keep != nil {
		// Docker bridges and the WireGuard tunnels to the VPS are not a way to the player:
		// announcing them shows the station's insides, and each check to them takes a port of a
		// player's NAT that hands out a new one per destination.
		settings.SetInterfaceFilter(func(name string) bool { return keep[name] || (cfg.IncludeLoopback && name == "lo") })
	}

	if cfg.PortMax != 0 {
		if err := settings.SetEphemeralUDPPortRange(cfg.PortMin, cfg.PortMax); err != nil {
			return nil, fmt.Errorf("set the UDP port range: %w", err)
		}
	}

	if cfg.PortGuesses > 0 {
		// A guessed pair answers later than the relay does; without the wait the relay is
		// taken and the connection stays on it.
		settings.SetRelayAcceptanceMinWait(guessRelayWait)
	}

	return settings, nil
}

func videoCapability(profile string) (webrtc.RTPCodecCapability, error) {
	profileLevelID, ok := h264ProfileLevelIDs[profile]
	if !ok {
		return webrtc.RTPCodecCapability{}, fmt.Errorf("%w: %q", ErrUnsupportedProfile, profile)
	}

	return webrtc.RTPCodecCapability{
		MimeType:    webrtc.MimeTypeH264,
		ClockRate:   90000,
		SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=" + profileLevelID,
		RTCPFeedback: []webrtc.RTCPFeedback{
			{Type: webrtc.TypeRTCPFBNACK},
			{Type: webrtc.TypeRTCPFBNACK, Parameter: pliParameter},
		},
	}, nil
}

func h265Capability() webrtc.RTPCodecCapability {
	return webrtc.RTPCodecCapability{
		MimeType:    webrtc.MimeTypeH265,
		ClockRate:   90000,
		SDPFmtpLine: h265Fmtp,
		RTCPFeedback: []webrtc.RTCPFeedback{
			{Type: webrtc.TypeRTCPFBNACK},
			{Type: webrtc.TypeRTCPFBNACK, Parameter: pliParameter},
		},
	}
}

func av1Capability() webrtc.RTPCodecCapability {
	return webrtc.RTPCodecCapability{
		MimeType:    webrtc.MimeTypeAV1,
		ClockRate:   90000,
		SDPFmtpLine: av1Fmtp,
		RTCPFeedback: []webrtc.RTCPFeedback{
			{Type: webrtc.TypeRTCPFBNACK},
			{Type: webrtc.TypeRTCPFBNACK, Parameter: pliParameter},
		},
	}
}

// maxAudioPacket is the largest RTP packet of the player's microphone read.
const maxAudioPacket = 1500

// readMicrophone hands each packet of the player's audio track to OnAudioIn until it ends.
func (p *Peer) readMicrophone(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
	if track.Kind() != webrtc.RTPCodecTypeAudio {
		return
	}

	buf := make([]byte, maxAudioPacket)

	for {
		n, _, err := track.Read(buf)
		if err != nil {
			return
		}

		if p.handlers.OnAudioIn != nil {
			p.handlers.OnAudioIn(buf[:n])
		}
	}
}

func audioCapability() webrtc.RTPCodecCapability {
	return webrtc.RTPCodecCapability{
		MimeType:    webrtc.MimeTypeOpus,
		ClockRate:   48000,
		Channels:    2,
		SDPFmtpLine: opusFmtp,
	}
}

func (p *Peer) setup(profile string, identity ed25519.PrivateKey) error {
	video, err := videoCapability(profile)
	if err != nil {
		return err
	}

	videoTrack, videoSender, err := p.addTrack(video, "video")
	if err != nil {
		return err
	}

	p.video.Store(videoTrack)

	p.videoSender = videoSender
	if p.audio, _, err = p.addTrack(audioCapability(), "audio"); err != nil {
		return err
	}

	// The audio goes both ways: the browser answers sendrecv and sends its microphone only when the
	// player turns it on.
	p.conn.OnTrack(p.readMicrophone)

	input, err := p.conn.CreateDataChannel(inputChannelLabel, nil)
	if err != nil {
		return fmt.Errorf("create data channel: %w", err)
	}

	p.input.Store(input)

	input.OnMessage(func(msg webrtc.DataChannelMessage) {
		if len(msg.Data) > 0 {
			p.handleInput(msg.Data)
		}
	})

	unordered, never := false, uint16(0)

	p.pad, err = p.conn.CreateDataChannel(padChannelLabel, &webrtc.DataChannelInit{Ordered: &unordered, MaxRetransmits: &never})
	if err != nil {
		return fmt.Errorf("create pad channel: %w", err)
	}

	pad := p.pad
	pad.OnOpen(func() {
		if p.handlers.OnPadOpen != nil {
			p.handlers.OnPadOpen(func(data []byte) error { return pad.SendText(string(data)) })
		}
	})

	p.pad.OnMessage(func(msg webrtc.DataChannelMessage) {
		if len(msg.Data) > 0 {
			p.handleInput(msg.Data)
		}
	})

	if identity != nil {
		if err := p.openIdentityChannel(identity); err != nil {
			return fmt.Errorf("create the identity channel: %w", err)
		}
	}

	if err := p.openKeysChannel(); err != nil {
		return fmt.Errorf("create the keys channel: %w", err)
	}

	p.conn.OnICECandidate(p.onICECandidate)
	p.conn.OnConnectionStateChange(p.onConnectionStateChange)

	return nil
}

// onICECandidate passes a gathered candidate, and the guesses made from it, to the handlers;
// nil ends the gathering.
func (p *Peer) onICECandidate(candidate *webrtc.ICECandidate) {
	if candidate == nil {
		if p.handlers.OnGatheringComplete != nil {
			p.handlers.OnGatheringComplete()
		}

		return
	}

	if p.handlers.OnCandidate == nil {
		return
	}

	init := candidate.ToJSON()

	out := Candidate{Candidate: init.Candidate}
	if init.SDPMid != nil {
		out.SDPMid = *init.SDPMid
	}

	if init.SDPMLineIndex != nil {
		out.SDPMLineIndex = *init.SDPMLineIndex
	}

	p.handlers.OnCandidate(out)

	for _, guess := range guessCandidates(*candidate, p.portGuesses) {
		p.handlers.OnCandidate(Candidate{Candidate: guess, SDPMid: out.SDPMid, SDPMLineIndex: out.SDPMLineIndex})
	}
}

// onConnectionStateChange tells the handlers that the connection is up or gone.
func (p *Peer) onConnectionStateChange(state webrtc.PeerConnectionState) {
	p.log.Debug("peer connection state changed", slog.String("state", state.String()))

	switch state {
	case webrtc.PeerConnectionStateConnected:
		p.logSelectedPair()
		p.startResendsLog()

		if p.handlers.OnConnected != nil {
			p.handlers.OnConnected()
		}
	case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
		p.notifyClosed()
	default:
		// The intermediate states need no action.
	}
}

func (p *Peer) addTrack(capability webrtc.RTPCodecCapability, id string) (*webrtc.TrackLocalStaticRTP, *webrtc.RTPSender, error) {
	track, err := webrtc.NewTrackLocalStaticRTP(capability, id, streamID)
	if err != nil {
		return nil, nil, fmt.Errorf("create %s track: %w", id, err)
	}

	sender, err := p.conn.AddTrack(track)
	if err != nil {
		return nil, nil, fmt.Errorf("add %s track: %w", id, err)
	}

	// Incoming RTCP must be read for the interceptors (NACK, reports) to work.
	go func() {
		for {
			packets, _, err := sender.ReadRTCP()
			if err != nil {
				return
			}

			if wantsKeyframe(packets) && p.handlers.OnKeyframeRequest != nil {
				p.handlers.OnKeyframeRequest()
			}
		}
	}()

	return track, sender, nil
}

// wantsKeyframe tells whether the remote side asked for a key frame.
func wantsKeyframe(packets []rtcp.Packet) bool {
	for _, packet := range packets {
		switch packet.(type) {
		case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
			return true
		}
	}

	return false
}

// Offer creates the local offer and returns its SDP. Candidates follow through OnCandidate.
func (p *Peer) Offer() (string, error) {
	offer, err := p.conn.CreateOffer(nil)
	if err != nil {
		return "", fmt.Errorf("create offer: %w", err)
	}

	if err := p.conn.SetLocalDescription(offer); err != nil {
		return "", fmt.Errorf("set local description: %w", err)
	}

	return offer.SDP, nil
}

// SetAnswer applies the remote answer and the candidates that arrived before it.
func (p *Peer) SetAnswer(sdp string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}

	if err := p.conn.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}); err != nil {
		return fmt.Errorf("set remote description: %w", err)
	}

	p.answered = true

	for _, ext := range p.videoSender.GetParameters().HeaderExtensions {
		// One-byte header ids are 1..14 (RFC 8285).
		if ext.URI == playoutDelayURI && ext.ID > 0 && ext.ID < 15 {
			p.playoutID.Store(uint32(ext.ID))
		}
	}

	codec, err := p.chooseCodec()
	if err != nil {
		return err
	}

	if p.handlers.OnCodec != nil {
		p.handlers.OnCodec(codec)
	}

	if p.fec.on() {
		p.log.Info("the browser's answer to FlexFEC", "taken", p.fecTaken())
	}

	for _, candidate := range p.pending {
		if err := p.conn.AddICECandidate(candidate); err != nil {
			return fmt.Errorf("add buffered candidate: %w", err)
		}
	}

	p.pending = nil

	return nil
}

// chooseCodec puts an AV1 track in place of the H.264 one when the answer puts AV1 first, an H.265
// one when it takes H.265. pion keeps the answer's order; a browser answers in the offer's, where
// AV1 is last, unless the page sets its codec preferences.
func (p *Peer) chooseCodec() (string, error) {
	codecs := p.videoSender.GetParameters().Codecs

	switch {
	case p.av1 && len(codecs) > 0 && strings.EqualFold(codecs[0].MimeType, webrtc.MimeTypeAV1):
		return CodecAV1, p.useTrack(av1Capability(), webrtc.MimeTypeAV1)
	case p.h265 && takes(codecs, webrtc.MimeTypeH265):
		return CodecH265, p.useTrack(h265Capability(), webrtc.MimeTypeH265)
	default:
		return CodecH264, nil
	}
}

// useTrack puts a track of the codec in place of the H.264 one the connection starts with.
func (p *Peer) useTrack(codec webrtc.RTPCodecCapability, mime string) error {
	track, err := webrtc.NewTrackLocalStaticRTP(codec, "video", streamID)
	if err != nil {
		return fmt.Errorf("create %s track: %w", mime, err)
	}

	if err := p.videoSender.ReplaceTrack(track); err != nil {
		return fmt.Errorf("switch to %s: %w", mime, err)
	}

	p.video.Store(track)
	p.resends.mime.Store(mime)

	return nil
}

func takes(codecs []webrtc.RTPCodecParameters, mime string) bool {
	for _, codec := range codecs {
		if strings.EqualFold(codec.MimeType, mime) {
			return true
		}
	}

	return false
}

// AddCandidate adds a remote ICE candidate; before the answer it is only remembered.
func (p *Peer) AddCandidate(candidate Candidate) error {
	init := webrtc.ICECandidateInit{
		Candidate:     candidate.Candidate,
		SDPMid:        &candidate.SDPMid,
		SDPMLineIndex: &candidate.SDPMLineIndex,
	}

	// The browser's outside addresses, as STUN and the relay saw one socket: what tells whether
	// its NAT gives each destination its own port. Its guessed ports are not logged.
	if outsideCandidate(candidate.Candidate) {
		p.log.Info("the browser's candidate", slog.String("candidate", candidate.Candidate))
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}

	if !p.answered {
		p.pending = append(p.pending, init)
		return nil
	}

	if err := p.conn.AddICECandidate(init); err != nil {
		return fmt.Errorf("add candidate: %w", err)
	}

	return nil
}

// WriteVideo sends one RTP packet of the video stream.
func (p *Peer) WriteVideo(raw []byte) error {
	packet, err := p.videoPacket(raw)
	if err != nil {
		return err
	}

	return p.video.Load().WriteRTP(packet)
}

// WriteAudio sends one RTP packet of the audio stream.
func (p *Peer) WriteAudio(packet []byte) error {
	_, err := p.audio.Write(packet)
	return err
}

// Close closes the connection. OnClosed is not called for a local close.
func (p *Peer) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}

	p.closed = true
	p.mu.Unlock()

	// Mark the notification as delivered: the owner asked for this close itself.
	p.closedOnce.Do(func() {})
	p.stopResendsLog()
	_ = p.conn.Close()
}

// startResendsLog starts the line a second of resends once, while the connection lives.
func (p *Peer) startResendsLog() {
	p.resendsOnce.Do(func() { go p.resends.logSeconds(p.log, p.done) })
}

func (p *Peer) stopResendsLog() {
	p.doneOnce.Do(func() { close(p.done) })
}

// logSelectedPair tells which addresses the connection came up on: a guessed one shows as a
// local srflx paired with the player's port.
func (p *Peer) logSelectedPair() {
	sctp := p.conn.SCTP()
	if sctp == nil || sctp.Transport() == nil {
		return
	}

	pair, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil {
		return
	}

	p.log.Info("connection path chosen", slog.String("pair", pair.String()))
}

// guessCandidates makes n server-reflexive candidates with the ports that follow c's, each a
// little less preferred than the one before. Other kinds of candidates get none.
func guessCandidates(c webrtc.ICECandidate, n int) []string {
	if c.Typ != webrtc.ICECandidateTypeSrflx || c.Protocol != webrtc.ICEProtocolUDP {
		return nil
	}

	guesses := make([]string, 0, n)
	for i := 1; i <= n && int(c.Port)+i <= 65535 && uint32(i) < c.Priority; i++ {
		guesses = append(guesses, fmt.Sprintf("candidate:guess%d%s %d udp %d %s %d typ srflx raddr %s rport %d",
			i, c.Foundation, c.Component, c.Priority-uint32(i), c.Address, int(c.Port)+i, c.RelatedAddress, c.RelatedPort))
	}

	return guesses
}

// physicalInterfaces names the interfaces backed by a device (a network card, Wi-Fi, a USB
// modem); bridges, veth and tunnels have none. Nil when there is no such list or no such
// interface, so the candidates are then gathered from every interface as before.
func physicalInterfaces(sysNet string) map[string]bool {
	entries, err := os.ReadDir(sysNet)
	if err != nil {
		return nil
	}

	keep := map[string]bool{}

	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(sysNet, e.Name(), "device")); err == nil {
			keep[e.Name()] = true
		}
	}

	if len(keep) == 0 {
		return nil
	}

	return keep
}

// outsideCandidate tells a server-reflexive or relayed candidate line that is not a guess.
func outsideCandidate(line string) bool {
	if strings.HasPrefix(strings.TrimPrefix(line, "a="), "candidate:guess") {
		return false
	}

	return strings.Contains(line, " typ srflx") || strings.Contains(line, " typ relay")
}

func (p *Peer) notifyClosed() {
	p.stopResendsLog()
	p.closedOnce.Do(func() {
		if p.handlers.OnClosed != nil {
			p.handlers.OnClosed()
		}
	})
}
