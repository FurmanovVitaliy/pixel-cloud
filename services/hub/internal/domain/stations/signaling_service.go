package stations

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// SignalingStream represents bidirectional signaling channel for a session.
type SignalingStream struct {
	SessionID   string
	StationName string
	// OwnerID is the user who created the play session; only they may connect.
	OwnerID int64
	// GameID is the library game the session plays; a player has one session at a time.
	GameID            string
	ClientToStationCh chan *WebRTCSignalingMessage
	StationToClientCh chan *WebRTCSignalingMessage
	CreatedAt         time.Time
	Ctx               context.Context //nolint:containedctx // the stream's lifetime context, canceled when it closes
	Cancel            context.CancelFunc
	closeOnce         sync.Once
	closed            bool
	closeMu           sync.RWMutex

	// PhaseMu serializes the session commands sent on behalf of the client, so that the
	// start of a new connection never overtakes the pause of the previous one.
	PhaseMu sync.Mutex

	// clientMu guards the client attachment, the expiry timer and the login session.
	clientMu sync.Mutex
	attached bool
	expiry   *time.Timer
	// login is the player's login session the play session was last opened or joined with;
	// the hub checks it is still alive while the player plays.
	login string
	// played is the time a client was connected before attachedAt; attachedAt is when the
	// connected client came, zero without one.
	played     time.Duration
	attachedAt time.Time
	// hostID is who installed the station, for the stats; 0 when nobody is on record.
	hostID int64
	// onClosed is told about the session once it closes.
	onClosed func(ClosedSession)
}

// ClosedSession is a session that has closed, with the time a client was connected to it.
type ClosedSession struct {
	PlayerID, HostID int64
	GameID           string
	Played           time.Duration
	EndedAt          time.Time
}

// SetHost records who installed the session's station.
func (s *SignalingStream) SetHost(userID int64) {
	s.clientMu.Lock()
	defer s.clientMu.Unlock()

	s.hostID = userID
}

// ClientAttached tells whether the player is connected to the session now.
func (s *SignalingStream) ClientAttached() bool {
	s.clientMu.Lock()
	defer s.clientMu.Unlock()

	return s.attached
}

// SetLoginSession records the player's login session the session was opened or joined with.
func (s *SignalingStream) SetLoginSession(id string) {
	s.clientMu.Lock()
	defer s.clientMu.Unlock()

	s.login = id
}

// LoginSession is the player's login session the session was last opened or joined with.
func (s *SignalingStream) LoginSession() string {
	s.clientMu.Lock()
	defer s.clientMu.Unlock()

	return s.login
}

// SafeClose ensures channels are closed only once.
func (s *SignalingStream) SafeClose() {
	s.closeOnce.Do(func() {
		// Cancel before taking the lock: it releases the senders that hold it.
		if s.Cancel != nil {
			s.Cancel()
		}

		// A closed session must not be closed again by its expiry, which would hit a
		// newer session under the same id.
		s.clientMu.Lock()
		if s.expiry != nil {
			s.expiry.Stop()
			s.expiry = nil
		}

		now := time.Now()
		if !s.attachedAt.IsZero() {
			s.played += now.Sub(s.attachedAt)
			s.attachedAt = time.Time{}
		}

		closed := ClosedSession{PlayerID: s.OwnerID, HostID: s.hostID, GameID: s.GameID, Played: s.played, EndedAt: now}
		s.clientMu.Unlock()

		// Not under the locks the closing callers hold: recording goes to Redis.
		if s.onClosed != nil {
			go s.onClosed(closed)
		}

		s.closeMu.Lock()
		defer s.closeMu.Unlock()

		// Close channels safely
		if s.ClientToStationCh != nil {
			close(s.ClientToStationCh)
			s.ClientToStationCh = nil
		}

		if s.StationToClientCh != nil {
			close(s.StationToClientCh)
			s.StationToClientCh = nil
		}

		s.closed = true
	})
}

// IsClosed returns whether the stream is closed.
func (s *SignalingStream) IsClosed() bool {
	s.closeMu.RLock()
	defer s.closeMu.RUnlock()

	return s.closed
}

// SignalingBus subscribes a station's signaling stream to cross-instance messages.
type SignalingBus interface {
	SubscribeStation(ctx context.Context, stationName string, out chan<- *WebRTCSignalingMessage) (stop func())
}

// StationSignalingConnection holds all signaling streams for a station and output channel.
type StationSignalingConnection struct {
	StationName     string
	Streams         map[string]*SignalingStream
	StationOutputCh chan *WebRTCSignalingMessage // Multiplexed output to station
	CreatedAt       time.Time
	LastSeen        time.Time
	Ctx             context.Context //nolint:containedctx // the connection's lifetime context, canceled when it closes
	Cancel          context.CancelFunc
	stopBus         func()
	mu              sync.RWMutex
	// forwarders tracks the per-session goroutines that write to StationOutputCh, so that
	// the channel is closed only after the last of them has stopped.
	forwarders sync.WaitGroup
}

// SignalingService is the signaling service.
type SignalingService struct {
	log      *slog.Logger
	stations sync.Map // stationName -> *StationSignalingConnection
	sessions sync.Map // sessionID -> stationName (for quick lookup)
	mu       sync.RWMutex
	// idleTimeout is how long a session without a connected client lives.
	idleTimeout time.Duration
	// onClosed is told about each session that closes.
	onClosed func(ClosedSession)
	bus      SignalingBus
}

// WithSignalingBus attaches a cross-instance signaling bus for stations.
func (s *SignalingService) WithSignalingBus(bus SignalingBus) *SignalingService {
	s.bus = bus
	return s
}

// OnClosed makes the service tell closed sessions to fn. Set it before sessions are created.
func (s *SignalingService) OnClosed(fn func(ClosedSession)) {
	s.onClosed = fn
}

// NewSignalingService creates a signaling service.
func NewSignalingService(log *slog.Logger, idleTimeout time.Duration) *SignalingService {
	return &SignalingService{log: log, idleTimeout: idleTimeout}
}

// RegisterStation registers a station for signaling.
func (s *SignalingService) RegisterStation(ctx context.Context, stationName string) error {
	log := s.log.With(
		slog.String("op", "SignalingService.RegisterStation"),
		slog.String("station_name", stationName),
	)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.stations.Load(stationName); exists {
		log.WarnContext(ctx, "station already registered for signaling")
		return nil
	}

	connCtx, cancel := context.WithCancel(context.Background())

	conn := &StationSignalingConnection{
		StationName:     stationName,
		Streams:         make(map[string]*SignalingStream),
		StationOutputCh: make(chan *WebRTCSignalingMessage, 100),
		CreatedAt:       time.Now(),
		LastSeen:        time.Now(),
		Ctx:             connCtx,
		Cancel:          cancel,
	}
	if s.bus != nil {
		conn.stopBus = s.bus.SubscribeStation(connCtx, stationName, conn.StationOutputCh)
	}

	s.stations.Store(stationName, conn)
	log.InfoContext(ctx, "station registered for signaling")

	return nil
}

// UnregisterStation cleans up all signaling streams for a station.
func (s *SignalingService) UnregisterStation(ctx context.Context, stationName string) {
	log := s.log.With(
		slog.String("op", "SignalingService.UnregisterStation"),
		slog.String("station_name", stationName),
	)

	value, exists := s.stations.Load(stationName)
	if !exists {
		log.WarnContext(ctx, "station not found")
		return
	}

	conn, ok := value.(*StationSignalingConnection)
	if !ok { //coverage:ignore stations map only stores *StationSignalingConnection
		log.ErrorContext(ctx, "invalid station connection type")
		return
	}

	// Safely close all active streams for this station. Canceling under conn.mu keeps
	// CreateSession from starting a forwarder that Wait below would miss.
	conn.mu.Lock()
	if conn.Cancel != nil {
		conn.Cancel()
	}

	stopBus := conn.stopBus
	conn.stopBus = nil

	for sessionID, stream := range conn.Streams {
		stream.SafeClose()
		s.sessions.Delete(sessionID)
		log.DebugContext(ctx, "closed signaling stream", slog.String("session_id", sessionID))
	}
	conn.mu.Unlock()

	if stopBus != nil {
		stopBus()
	}

	// Close station output channel once nothing writes to it any more
	conn.forwarders.Wait()

	if conn.StationOutputCh != nil {
		close(conn.StationOutputCh)
	}

	s.stations.Delete(stationName)
	log.InfoContext(ctx, "station unregistered from signaling")
}

// CreateSession creates a new signaling stream for a session.
func (s *SignalingService) CreateSession(ctx context.Context, sessionID, stationName string, ownerID int64, gameID string) (*SignalingStream, error) {
	log := s.log.With(
		slog.String("op", "SignalingService.CreateSession"),
		slog.String("session_id", sessionID),
		slog.String("station_name", stationName),
	)

	// Check if session already exists
	if _, exists := s.sessions.Load(sessionID); exists {
		log.ErrorContext(ctx, "session already exists")
		return nil, ErrSignalingStreamExists
	}

	// Get station connection
	value, exists := s.stations.Load(stationName)
	if !exists {
		log.ErrorContext(ctx, "station not found")
		return nil, ErrStationNotFound
	}

	conn, ok := value.(*StationSignalingConnection)
	if !ok { //coverage:ignore stations map only stores *StationSignalingConnection
		log.ErrorContext(ctx, "invalid station connection type")
		return nil, ErrInvalidStationConnection
	}

	// The session outlives the request that creates it: the player connects later.
	streamCtx, cancel := context.WithCancel(context.Background())

	stream := &SignalingStream{
		SessionID:         sessionID,
		StationName:       stationName,
		OwnerID:           ownerID,
		GameID:            gameID,
		ClientToStationCh: make(chan *WebRTCSignalingMessage, 100),
		StationToClientCh: make(chan *WebRTCSignalingMessage, 100),
		CreatedAt:         time.Now(),
		Ctx:               streamCtx,
		Cancel:            cancel,
		onClosed:          s.onClosed,
	}

	// Add stream to station, unless the station is being unregistered
	conn.mu.Lock()
	if conn.Ctx.Err() != nil {
		conn.mu.Unlock()
		cancel()
		log.ErrorContext(ctx, "station is being unregistered")

		return nil, ErrStationNotFound
	}

	conn.Streams[sessionID] = stream
	conn.forwarders.Add(1)
	conn.mu.Unlock()

	// Register session for quick lookup
	s.sessions.Store(sessionID, stationName)

	go forwardToStation(conn, stream, stream.ClientToStationCh)

	// No client yet: the session expires unless one connects in time.
	stream.clientMu.Lock()
	s.armExpiryLocked(stream)
	stream.clientMu.Unlock()

	log.InfoContext(ctx, "session created")

	return stream, nil
}

// AttachClient connects the client to its session. Only one client is connected at a
// time.
func (s *SignalingService) AttachClient(sessionID string) (*SignalingStream, error) {
	stream, err := s.GetSession(sessionID)
	if err != nil {
		return nil, err
	}

	stream.clientMu.Lock()
	defer stream.clientMu.Unlock()

	if stream.IsClosed() {
		// Being closed, about to disappear from the maps.
		return nil, ErrSignalingStreamNotFound
	}

	if stream.attached {
		return nil, ErrClientAlreadyAttached
	}

	stream.attached = true
	stream.attachedAt = time.Now()

	if stream.expiry != nil {
		stream.expiry.Stop()
		stream.expiry = nil
	}

	return stream, nil
}

// DropQueuedMessages drops the messages queued in both directions of a session: they
// belong to a previous connection of the client.
func (s *SignalingService) DropQueuedMessages(sessionID string) error {
	stream, err := s.GetSession(sessionID)
	if err != nil {
		return err
	}

	stream.closeMu.RLock()
	defer stream.closeMu.RUnlock()

	drain(stream.ClientToStationCh)
	drain(stream.StationToClientCh)

	return nil
}

// DetachClient disconnects the client from its session. The session stays for the
// client to come back and is closed after the idle timeout.
func (s *SignalingService) DetachClient(sessionID string) error {
	stream, err := s.GetSession(sessionID)
	if err != nil {
		return err
	}

	stream.clientMu.Lock()
	defer stream.clientMu.Unlock()

	if stream.attached && !stream.attachedAt.IsZero() {
		stream.played += time.Since(stream.attachedAt)
		stream.attachedAt = time.Time{}
	}

	stream.attached = false
	s.armExpiryLocked(stream)

	return nil
}

// armExpiryLocked (re)starts the timer that closes a session without a client. The
// caller holds stream.clientMu.
func (s *SignalingService) armExpiryLocked(stream *SignalingStream) {
	if stream.expiry != nil {
		stream.expiry.Stop()
		stream.expiry = nil
	}

	if s.idleTimeout <= 0 {
		return
	}

	var timer *time.Timer

	timer = time.AfterFunc(s.idleTimeout, func() {
		stream.clientMu.Lock()

		expired := stream.expiry == timer && !stream.attached
		if expired {
			stream.expiry = nil
		}
		stream.clientMu.Unlock()

		if expired {
			_ = s.CloseSession(context.Background(), stream.SessionID)
		}
	})
	stream.expiry = timer
}

// drain drops whatever is queued in ch without blocking.
func drain(ch chan *WebRTCSignalingMessage) {
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

// GetSession retrieves an existing signaling stream by session ID.
func (s *SignalingService) GetSession(sessionID string) (*SignalingStream, error) {
	stationValue, exists := s.sessions.Load(sessionID)
	if !exists {
		return nil, ErrSignalingStreamNotFound
	}

	stationName, ok := stationValue.(string)
	if !ok { //coverage:ignore sessions map only stores string station names
		return nil, ErrInvalidStationConnection
	}

	value, exists := s.stations.Load(stationName)
	if !exists { //coverage:ignore session is unregistered before station is removed
		return nil, ErrStationNotFound
	}

	conn, ok := value.(*StationSignalingConnection)
	if !ok { //coverage:ignore stations map only stores *StationSignalingConnection
		return nil, ErrInvalidStationConnection
	}

	conn.mu.RLock()
	stream, exists := conn.Streams[sessionID]
	conn.mu.RUnlock()

	if !exists { //coverage:ignore sessions map and conn.Streams are updated together
		return nil, ErrSignalingStreamNotFound
	}

	return stream, nil
}

// CloseSession closes and cleans up a signaling stream.
func (s *SignalingService) CloseSession(ctx context.Context, sessionID string) error {
	log := s.log.With(
		slog.String("op", "SignalingService.CloseSession"),
		slog.String("session_id", sessionID),
	)

	stream, err := s.GetSession(sessionID)
	if err != nil {
		log.WarnContext(ctx, "session not found", slog.Any("error", err))
		return err
	}

	// Safe close - can be called multiple times
	stream.SafeClose()

	// Clean up from station connection
	value, exists := s.stations.Load(stream.StationName)
	if exists {
		conn, ok := value.(*StationSignalingConnection)
		if ok {
			conn.mu.Lock()
			delete(conn.Streams, sessionID)
			conn.mu.Unlock()
		}
	}

	// Remove from sessions map
	s.sessions.Delete(sessionID)

	log.InfoContext(ctx, "session closed")

	return nil
}

// Sessions returns the open sessions.
func (s *SignalingService) Sessions() []*SignalingStream {
	var open []*SignalingStream

	s.sessions.Range(func(key, _ any) bool {
		if stream, err := s.GetSession(key.(string)); err == nil && !stream.IsClosed() { //nolint:errcheck,forcetypeassert // the map is keyed by session id
			open = append(open, stream)
		}

		return true
	})

	return open
}

// FindByOwner returns the open session of the player, if any.
func (s *SignalingService) FindByOwner(ownerID int64) (*SignalingStream, bool) {
	var found *SignalingStream

	s.sessions.Range(func(key, _ any) bool {
		stream, err := s.GetSession(key.(string)) //nolint:errcheck,forcetypeassert // the map is keyed by session id
		if err == nil && stream.OwnerID == ownerID && !stream.IsClosed() {
			found = stream
			return false
		}

		return true
	})

	return found, found != nil
}

// GetStationConnection retrieves station connection.
func (s *SignalingService) GetStationConnection(stationName string) (*StationSignalingConnection, error) {
	value, exists := s.stations.Load(stationName)
	if !exists {
		return nil, ErrStationNotFound
	}

	conn, ok := value.(*StationSignalingConnection)
	if !ok { //coverage:ignore stations map only stores *StationSignalingConnection
		return nil, ErrInvalidStationConnection
	}

	return conn, nil
}

// RouteToStation routes message from client to station.
func (s *SignalingService) RouteToStation(ctx context.Context, msg *WebRTCSignalingMessage) error {
	return s.route(ctx, msg, func(stream *SignalingStream) chan *WebRTCSignalingMessage { return stream.ClientToStationCh })
}

// RouteToClient routes message from station to client.
func (s *SignalingService) RouteToClient(ctx context.Context, msg *WebRTCSignalingMessage) error {
	return s.route(ctx, msg, func(stream *SignalingStream) chan *WebRTCSignalingMessage { return stream.StationToClientCh })
}

// route writes msg to the channel of its session that out picks, waiting up to two seconds.
func (s *SignalingService) route(ctx context.Context, msg *WebRTCSignalingMessage, out func(*SignalingStream) chan *WebRTCSignalingMessage) error {
	stream, err := s.GetSession(msg.SessionID)
	if err != nil {
		return err
	}

	// The lock keeps SafeClose from closing the channel while it is written to.
	stream.closeMu.RLock()
	defer stream.closeMu.RUnlock()

	if stream.closed {
		return ErrStreamClosed
	}

	timeout := 2 * time.Second
	select {
	case out(stream) <- msg:
		return nil
	case <-time.After(timeout):
		return ErrSignalingTimeout
	case <-ctx.Done():
		return ctx.Err()
	case <-stream.Ctx.Done():
		return ErrStreamClosed
	}
}

// forwardToStation moves the messages of one session to the station's output channel as
// they arrive, keeping their order. It waits for room in the output channel instead of
// dropping: the backpressure reaches RouteToStation, which fails with a timeout.
func forwardToStation(conn *StationSignalingConnection, stream *SignalingStream, clientCh <-chan *WebRTCSignalingMessage) {
	defer conn.forwarders.Done()

	for {
		select {
		case msg, ok := <-clientCh:
			if !ok {
				return
			}

			if msg == nil {
				continue
			}

			if msg.StationName == "" {
				msg.StationName = conn.StationName
			}

			select {
			case conn.StationOutputCh <- msg:
			case <-stream.Ctx.Done():
				return
			case <-conn.Ctx.Done():
				return
			}
		case <-stream.Ctx.Done():
			return
		case <-conn.Ctx.Done():
			return
		}
	}
}
