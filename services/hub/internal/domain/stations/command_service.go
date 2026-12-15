package stations

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

// IdentityGenerator is the identity generator.
type IdentityGenerator interface {
	GenerateID() string
}

// CommandBus routes commands to the hub instance that holds a station's command stream.
type CommandBus interface {
	SendCommand(ctx context.Context, stationID string, cmd *CommandMessage) (*CommandResponse, error)
	SubscribeStation(ctx context.Context, stationID string, handler func(context.Context, *CommandMessage) (*CommandResponse, error)) (stop func())
}

// PendingCommand is the pending command.
type PendingCommand struct {
	ID          string
	StationName string
	Command     *CommandMessage
	CreatedAt   time.Time
	Timeout     time.Duration
	RetryCount  int
	MaxRetries  int
	ResponseCh  chan *CommandResponse
	ErrCh       chan error
	Ctx         context.Context //nolint:containedctx // the pending command's own context, canceled with it
	Cancel      context.CancelFunc
}

type stationConnection struct {
	createdAt time.Time
	// address is where the station registered from.
	address string
	// geo is where the station said it is when it registered; it is written to Redis again
	// when the station comes back after a break.
	geo Geo
	// health is what the station said of itself when it registered.
	health Health

	// mu guards the command channel of the current StreamData of the station.
	mu        sync.Mutex
	commandCh chan<- *CommandMessage
	// done is closed when commandCh stops being read: its stream ended or was replaced.
	// The channel itself is never closed, so a late writer cannot panic.
	done     chan struct{}
	stopBus  func()
	lastSeen time.Time
	// generation counts the command streams of the station; a stream that ended is
	// forgotten only if no newer one has come since.
	generation uint64
}

// current returns the command channel of the station and the signal of its end; a nil
// channel means the station has no command stream.
func (c *stationConnection) current() (chan<- *CommandMessage, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.commandCh, c.done
}

// CommandService is the command service.
type CommandService struct {
	log               *slog.Logger
	stations          sync.Map // stationName -> *stationConnection
	pendingCommands   sync.Map // CommandID -> *PendingCommand
	commandTimeout    time.Duration
	identityGenerator IdentityGenerator
	maxRetries        int
	bus               CommandBus
}

// NewCommandService creates a command service.
func NewCommandService(log *slog.Logger, identityGenerator IdentityGenerator, commandTimeout time.Duration, maxRetries int) *CommandService {
	return &CommandService{
		log:               log,
		identityGenerator: identityGenerator,
		commandTimeout:    commandTimeout,
		maxRetries:        maxRetries,
	}
}

// WithCommandBus attaches a cross-instance command bus (e.g. Redis Pub/Sub).
func (s *CommandService) WithCommandBus(bus CommandBus) *CommandService {
	s.bus = bus
	return s
}

// RegisterStation registers a station in command service.
func (s *CommandService) RegisterStation(ctx context.Context, station Station) error {
	op := "CommandService.RegisterStation"
	log := s.log.With(slog.String("op", op), slog.String("station_name", station.ID))

	conn := &stationConnection{
		address:   station.Address,
		geo:       station.Geo,
		health:    station.Health,
		commandCh: nil,
		createdAt: time.Now(),
		lastSeen:  time.Now(),
	}
	s.stations.Store(station.ID, conn)

	log.InfoContext(ctx, "station registered successfully")

	return nil
}

// StationAt reports whether the station registered with this hub process from address. A
// station registered without an address is at none.
func (s *CommandService) StationAt(stationID, address string) bool {
	value, ok := s.stations.Load(stationID)
	if !ok || address == "" {
		return false
	}

	return value.(*stationConnection).address == address //nolint:errcheck,forcetypeassert // stations holds only *stationConnection
}

// StationAddress is the address the station registered from; empty for an unknown station.
func (s *CommandService) StationAddress(stationID string) string {
	value, ok := s.stations.Load(stationID)
	if !ok {
		return ""
	}

	return value.(*stationConnection).address //nolint:errcheck,forcetypeassert // stations holds only *stationConnection
}

// Stations are the stations registered with this hub process: name, address, when they
// registered and whether their command stream is open now. One whose stream ended stays a
// while, in case it comes back.
func (s *CommandService) Stations() []Station {
	var stations []Station
	s.stations.Range(func(key, value any) bool {
		conn := value.(*stationConnection) //nolint:errcheck,forcetypeassert // stations holds only *stationConnection
		name := key.(string)               //nolint:errcheck,forcetypeassert // stations is keyed by station name
		commandCh, _ := conn.current()
		stations = append(stations, Station{
			ID: name, Address: conn.address, ConnectedAt: conn.createdAt, Connected: commandCh != nil, Health: conn.health,
		})

		return true
	})

	return stations
}

// StationGeo is where the station said it is when it registered with this hub process.
func (s *CommandService) StationGeo(stationID string) (Geo, bool) {
	value, ok := s.stations.Load(stationID)
	if !ok {
		return Geo{}, false
	}

	return value.(*stationConnection).geo, true //nolint:errcheck,forcetypeassert // stations holds only *stationConnection
}

// DetachedAt returns the stations registered from address whose command stream has ended,
// each with the generation of its last stream; none for an empty address.
func (s *CommandService) DetachedAt(address string) map[string]uint64 {
	detached := map[string]uint64{}
	if address == "" {
		return detached
	}

	s.stations.Range(func(key, value any) bool {
		conn := value.(*stationConnection) //nolint:errcheck,forcetypeassert // stations holds only *stationConnection
		conn.mu.Lock()
		if conn.address == address && conn.commandCh == nil {
			detached[key.(string)] = conn.generation //nolint:errcheck,forcetypeassert // stations is keyed by station name
		}
		conn.mu.Unlock()

		return true
	})

	return detached
}

// HasStation reports whether the station registered with this hub process.
func (s *CommandService) HasStation(stationID string) bool {
	_, ok := s.stations.Load(stationID)
	return ok
}

// SetStationCommandChannel sets the channel commands to the station are sent to.
func (s *CommandService) SetStationCommandChannel(ctx context.Context, stationID string, commandCh chan<- *CommandMessage) error {
	op := "CommandService.SetStationCommandChannel"
	log := s.log.With(slog.String("op", op), slog.String("station_id", stationID))

	value, exists := s.stations.Load(stationID)
	if !exists {
		log.ErrorContext(ctx, "station not found")
		return ErrStationNotFound
	}

	conn, ok := value.(*stationConnection)
	if !ok { //coverage:ignore stations map only stores *stationConnection
		log.ErrorContext(ctx, "invalid station connection type")
		return ErrInvalidStationConnection
	}

	conn.mu.Lock()
	if conn.done != nil {
		// Commands waiting on the previous stream will never be answered.
		close(conn.done)
	}

	oldStopBus := conn.stopBus
	conn.commandCh = commandCh
	conn.done = make(chan struct{})
	conn.lastSeen = time.Now()
	conn.generation++

	var stopBus func()
	if s.bus != nil {
		stopBus = s.bus.SubscribeStation(ctx, stationID, func(c context.Context, cmd *CommandMessage) (*CommandResponse, error) {
			return s.sendLocalCommand(c, stationID, cmd)
		})
	}

	conn.stopBus = stopBus
	conn.mu.Unlock()

	if oldStopBus != nil {
		oldStopBus()
	}

	log.InfoContext(ctx, "command channel successfully assigned to station")

	return nil
}

// ClearStationCommandChannel detaches the command channel of a station whose stream has
// ended. Commands waiting on it fail at once with ErrStationDisconnected. A channel that
// has already been replaced by a newer stream is left alone. It returns the generation of
// the detached stream, and false when nothing was detached.
func (s *CommandService) ClearStationCommandChannel(stationID string, commandCh chan<- *CommandMessage) (uint64, bool) {
	value, exists := s.stations.Load(stationID)
	if !exists {
		return 0, false
	}

	conn, ok := value.(*stationConnection)
	if !ok { //coverage:ignore stations map only stores *stationConnection
		return 0, false
	}

	conn.mu.Lock()

	if conn.commandCh != commandCh {
		conn.mu.Unlock()
		return 0, false
	}

	close(conn.done)
	conn.commandCh, conn.done = nil, nil
	stopBus := conn.stopBus
	conn.stopBus = nil
	gen := conn.generation
	conn.mu.Unlock()

	if stopBus != nil {
		stopBus()
	}

	return gen, true
}

// UnregisterIfStillDetached forgets a station whose command stream of the generation has
// ended and has not been replaced, and reports whether it did.
func (s *CommandService) UnregisterIfStillDetached(ctx context.Context, stationID string, generation uint64) bool {
	value, exists := s.stations.Load(stationID)
	if !exists {
		return false
	}

	conn, ok := value.(*stationConnection)
	if !ok { //coverage:ignore stations map only stores *stationConnection
		return false
	}

	conn.mu.Lock()

	detached := conn.commandCh == nil && conn.generation == generation
	if detached {
		// Under the lock, so a stream attaching now finds the station gone and the
		// station registers again.
		s.stations.Delete(stationID)
	}
	conn.mu.Unlock()

	if detached {
		s.UnregisterStation(ctx, stationID)
	}

	return detached
}

// SendCommand sends the command to the station and waits for its response.
func (s *CommandService) SendCommand(ctx context.Context, stationID string, command *CommandMessage) (*CommandResponse, error) {
	if command.ID == "" {
		command.ID = s.identityGenerator.GenerateID()
	}

	// A command without a wait of its own takes the service's, before it goes anywhere: the
	// station and another hub instance read the same value.
	if command.Timeout <= 0 {
		command.Timeout = s.commandTimeout
	}

	resp, err := s.sendLocalCommand(ctx, stationID, command)
	if s.bus != nil && (errors.Is(err, ErrStationNotFound) || errors.Is(err, ErrInvalidStationConnection)) {
		return s.bus.SendCommand(ctx, stationID, command)
	}

	return resp, err
}

func (s *CommandService) sendLocalCommand(ctx context.Context, stationID string, command *CommandMessage) (*CommandResponse, error) {
	op := "commandService.SendCommand"
	log := s.log.With(slog.String("op", op), slog.String("station_id", stationID), slog.String("command_id", command.ID))

	if command.ID == "" {
		command.ID = s.identityGenerator.GenerateID()
	}

	value, exists := s.stations.Load(stationID)
	if !exists {
		return nil, ErrStationNotFound
	}

	conn, ok := value.(*stationConnection)
	if !ok { //coverage:ignore stations map only stores *stationConnection
		return nil, ErrInvalidStationConnection
	}

	commandCh, done := conn.current()
	if commandCh == nil {
		return nil, ErrInvalidStationConnection
	}

	// A command may set its own wait (CreatePlaySession restores the player's data first);
	// otherwise the service's applies (SendCommand fills it in).
	timeout := s.commandTimeout
	if command.Timeout > 0 {
		timeout = command.Timeout
	}

	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	pending := &PendingCommand{
		ID:          command.ID,
		StationName: stationID,
		Command:     command,
		CreatedAt:   time.Now(),
		Timeout:     timeout,
		MaxRetries:  s.maxRetries,
		ResponseCh:  make(chan *CommandResponse, 1),
		ErrCh:       make(chan error, 1),
		Ctx:         cmdCtx,
		Cancel:      cancel,
	}

	s.pendingCommands.Store(command.ID, pending)
	defer func() {
		s.pendingCommands.Delete(command.ID)
		cancel()
	}()

	log.DebugContext(ctx, "sending command to station")

	return s.sendWithRetry(ctx, pending, commandCh, done)
}

// pendingFor is the pending command the station's response answers.
func (s *CommandService) pendingFor(ctx context.Context, log *slog.Logger, stationID string, response *CommandResponse) (*PendingCommand, error) {
	if response.ID == "" {
		log.ErrorContext(ctx, "response without command id")
		return nil, ErrMissingCommandID
	}

	value, exists := s.pendingCommands.Load(response.ID)
	if !exists {
		// Expected when the sender gave up first, e.g. the player left during CreatePlaySession.
		log.WarnContext(ctx, "command not found, its sender is gone")
		return nil, ErrCommandNotFound
	}

	pending, ok := value.(*PendingCommand)
	if !ok { //coverage:ignore pendingCommands map only stores *PendingCommand
		log.ErrorContext(ctx, "invalid pending command type")
		return nil, ErrInvalidPendingCommand
	}

	if pending.StationName != stationID {
		log.ErrorContext(ctx, "response station mismatch",
			slog.String("expected_station", pending.StationName),
			slog.String("actual_station", stationID),
		)

		return nil, ErrStationMismatch
	}

	return pending, nil
}

// HandleCommandResponse passes the station's response to the command's sender.
func (s *CommandService) HandleCommandResponse(ctx context.Context, stationID string, response *CommandResponse) error {
	op := "commandService.HandleCommandResponse"
	log := s.log.With(
		slog.String("op", op),
		slog.String("station_id", stationID),
		slog.String("command_id", response.ID),
		slog.String("status", string(response.Status)),
	)

	pending, err := s.pendingFor(ctx, log, stationID, response)
	if err != nil {
		return err
	}

	// Handle response based on status
	switch response.Status {
	case CommandStatusCompleted:
		log.DebugContext(ctx, "command completed successfully")

		select {
		case pending.ResponseCh <- response:
			return nil
		case <-pending.Ctx.Done():
			log.WarnContext(ctx, "command response received after timeout")
			return ErrCommandTimeout
		}
	case CommandStatusFailed:
		log.WarnContext(ctx, "command failed")

		select {
		case pending.ErrCh <- apperror.New("command-execution", response.ErrorCode, response.ErrorMessage):
			return nil
		case <-pending.Ctx.Done():
			log.WarnContext(ctx, "command error received after timeout")
			return ErrCommandTimeout
		}
	case CommandStatusTimedOut:
		log.WarnContext(ctx, "command timed out")

		select {
		case pending.ErrCh <- apperror.New("command-execution", response.ErrorCode, response.ErrorMessage):
			return nil
		case <-pending.Ctx.Done():
			log.WarnContext(ctx, "command timeout received after timeout")
			return ErrCommandTimeout
		}
	default:
		log.DebugContext(ctx, "command response with unknown status", slog.String("status", string(response.Status)))

		select {
		case pending.ResponseCh <- response:
			return nil
		case <-pending.Ctx.Done():
			log.WarnContext(ctx, "command response received after timeout")
			return ErrResponseAfterTimeout
		default:
			log.ErrorContext(ctx, "failed to deliver command response - channel blocked")
			return ErrResponseChannelBlocked
		}
	}
}

// UnregisterStation cancels the station's pending commands and forgets the station.
func (s *CommandService) UnregisterStation(ctx context.Context, stationID string) {
	op := "commandService.UnregisterStation"
	log := s.log.With(slog.String("op", op), slog.String("station_name", stationID))

	// Cancel all pending commands for this station
	s.pendingCommands.Range(func(key, value any) bool {
		pending, ok := value.(*PendingCommand)
		if ok && pending.StationName == stationID {
			pending.Cancel()
			s.pendingCommands.Delete(key)
			log.DebugContext(ctx, "canceled pending command for unregistered station", slog.String("command_id", pending.ID))
		}

		return true
	})

	s.stations.Delete(stationID)
	log.DebugContext(ctx, "command service unregistered station")
}

// sendWithRetry delivers the command and waits for the answer. Writing into a busy
// command channel is retried up to pending.MaxRetries times. A command the station has
// received and answered with a failure is sent again only up to the command's own
// MaxRetries (never more than pending.MaxRetries): session commands set it to 0 because
// repeating them is not safe.
func (s *CommandService) sendWithRetry(
	ctx context.Context,
	pending *PendingCommand,
	commandCh chan<- *CommandMessage,
	done <-chan struct{},
) (*CommandResponse, error) {
	log := s.log.With(slog.String("command_id", pending.ID), slog.String("station_name", pending.StationName))

	maxResends := min(int(pending.Command.MaxRetries), pending.MaxRetries)
	busy, resends := 0, 0

	for {
		// select picks among ready cases at random: a caller that has already given up
		// must not get its command delivered.
		if pending.Ctx.Err() != nil {
			return nil, ErrCommandTimeout
		}

		select {
		case commandCh <- pending.Command:
			log.DebugContext(ctx, "command sent successfully", slog.Int("resends", resends))

			// Command sent successfully, wait for response
			response, retry, err := awaitAnswer(ctx, log, pending, done, &resends, maxResends)
			if !retry {
				return response, err
			}
		case <-pending.Ctx.Done():
			return nil, ErrCommandTimeout
		case <-done:
			return nil, ErrStationDisconnected
		case <-time.After(time.Second):
			// Channel full: the command was not delivered, so trying again is safe.
			if busy >= pending.MaxRetries {
				return nil, ErrStationBusy
			}

			busy++
			log.WarnContext(ctx, "station command channel busy, retrying", slog.Int("attempt", busy))
		}
	}
}

// awaitAnswer waits for the answer to a delivered command. retry tells that the command
// failed and goes again after the backoff; resends counts those.
func awaitAnswer(ctx context.Context, log *slog.Logger, pending *PendingCommand, done <-chan struct{}, resends *int, maxResends int) (response *CommandResponse, retry bool, err error) {
	select {
	case response := <-pending.ResponseCh:
		log.DebugContext(ctx, "received successful response")
		return response, false, nil
	case err := <-pending.ErrCh:
		if *resends >= maxResends {
			return nil, false, err
		}

		*resends++
		backoffDelay := time.Duration(*resends) * time.Second
		log.WarnContext(ctx, "command failed, retrying",
			slog.Int("attempt", *resends),
			slog.String("backoff", backoffDelay.String()),
			slog.Any("error", err),
		)

		select {
		case <-time.After(backoffDelay):
		case <-pending.Ctx.Done():
			return nil, false, ErrCommandTimeout
		}

		return nil, true, nil
	case <-pending.Ctx.Done():
		log.WarnContext(ctx, "command timeout")
		return nil, false, ErrCommandTimeout
	case <-done:
		log.WarnContext(ctx, "station command stream ended before the answer")
		return nil, false, ErrStationDisconnected
	}
}
