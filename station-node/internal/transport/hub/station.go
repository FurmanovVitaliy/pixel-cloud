package hub

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
	"google.golang.org/grpc"
)

// ╭────────────────────────────╮
// │ 	  Station Node & Config   │
// ╰────────────────────────────╯

// Services are what the station runs the hub's commands with and reports of.
type Services struct {
	MonitoringService Load
	ScannerService    Library
	SessionService    Sessions
}

// Station is the station as the hub sees it: it registers, runs the hub's commands, reports its
// load, library and ended sessions, and relays the signaling of its sessions' streams.
type Station struct {
	log  *slog.Logger
	name string
	env  string // Environment: local, dev, prod

	services Services
	// locator says where the station is; the zero Locator, an unknown place.
	locator link.Locator

	interlinkService *link.Interlink
	// signalSink sends the offers and candidates of the sessions' streams to the hub.
	signalSink *hubSignalSink
	// timeouts bound the hub's commands by type.
	timeouts map[link.CommandType]time.Duration
	// responseWait bounds the wait for room to queue a command's answer.
	responseWait time.Duration

	taskSendCh    chan *link.Task
	commandRecvCh chan *link.Command
	commandSendCh chan *link.CommandResponse
	signalSendCh  chan *link.WrtcSignalMessage
	signalRecvCh  chan *link.WrtcSignalMessage
	// stopSignals ends the sending of stream signaling; pion goroutines may still try
	// to send after the processors are gone, so signalSendCh is never closed.
	stopSignals context.CancelFunc
	// endedCh carries the sessions that ended to the hub (SESSION_ENDED). It is never closed:
	// the session service may report from its own goroutines until it stops.
	endedCh chan string
	// Lifecycle management
	ctx    context.Context //nolint:containedctx // the node's lifetime context
	cancel context.CancelFunc
	// wg holds the station's own goroutines: commands, reports, signals, ended sessions.
	wg sync.WaitGroup
}

// New creates the station: its link to the hub over hubClient and the queues between them; it
// starts nothing.
func New(log *slog.Logger, hubClient *grpc.ClientConn, services Services, env string) *Station {
	log = log.With(slog.String("component", "station"))
	config := DefaultConfig()

	sendTasksCh := make(chan *link.Task, config.SendChannelSize)
	commandRecvCh := make(chan *link.Command, config.RecvChannelSize)
	commandSendCh := make(chan *link.CommandResponse, config.RecvChannelSize)
	signalSendCh := make(chan *link.WrtcSignalMessage, config.RecvChannelSize)
	signalRecvCh := make(chan *link.WrtcSignalMessage, config.RecvChannelSize)

	interlinkService := link.NewInterlinkService(log, hubClient, &link.Config{
		MaxBackoff:     config.InterlinkConfig.MaxBackoff,
		SendTimeout:    config.InterlinkConfig.SendTimeout,
		ReceiveTimeout: config.InterlinkConfig.ReceiveTimeout,
		MaxRetries:     config.InterlinkConfig.MaxRetries,
		RetryInterval:  config.InterlinkConfig.RetryInterval,
	})
	// A full channel loses the report: the hub then closes the session when it expires.
	endedCh := make(chan string, 64)

	services.SessionService.OnSessionEnded(func(sessionID string) {
		select {
		case endedCh <- sessionID:
		default:
		}
	})

	signalsCtx, stopSignals := context.WithCancel(context.Background())

	return &Station{
		log:              log,
		env:              env,
		services:         services,
		interlinkService: interlinkService,
		signalSink:       newHubSignalSink(signalsCtx, log, signalSendCh),
		timeouts:         commandTimeouts(),
		responseWait:     sendResponseWait,
		taskSendCh:       sendTasksCh,
		commandRecvCh:    commandRecvCh,
		commandSendCh:    commandSendCh,
		signalSendCh:     signalSendCh,
		signalRecvCh:     signalRecvCh,
		stopSignals:      stopSignals,
		endedCh:          endedCh,
	}
}

// HubName is the name the hub knows the station by; it changes when the hub restarts.
func (s *Station) HubName() string { return s.interlinkService.Name() }

//	╭────────────────────────────╮
//	│ 	        Lifecycle         │
//	╰────────────────────────────╯

// Start starts the station node.
func (s *Station) Start(ctx context.Context) error {
	log := s.log.With(slog.String("op", "station.Start"))
	log.InfoContext(ctx, "starting station node")

	// Create cancellable context for lifecycle management
	s.ctx, s.cancel = context.WithCancel(ctx)

	// Check if we should try to connect to Hub
	isDev := s.env == "local" || s.env == "dev"

	// Try to get geo data and register with Hub
	hubConnected, err := s.connectHub(ctx, log, isDev)
	if err != nil {
		return err
	}

	if !hubConnected && isDev {
		log.InfoContext(ctx, "💡 Tip: Use Debug API at http://localhost:8080/debug/health to test the station")
	}

	s.wg.Add(5)

	go s.runEvery(s.ctx, loadEvery, s.reportLoad)
	go s.runEvery(s.ctx, libraryEvery, s.scanLibrary)
	go s.runCommands(s.ctx)
	go s.processSignals(s.ctx)
	go s.reportEndedSessions(s.ctx)

	log.InfoContext(ctx, "station node started successfully")

	return nil
}

// connectHub registers the station with the hub and starts the interlink; in the local and
// dev environments a failure leaves the station standalone instead of stopping it.
func (s *Station) connectHub(ctx context.Context, log *slog.Logger, isDev bool) (bool, error) {
	// A place the station could not learn is an unknown one: the hub still sends players to it.
	location, err := s.locator.Locate(s.ctx)
	if err != nil {
		log.WarnContext(ctx, "the station's place is unknown", slog.Any("error", err))
	}
	// The hub tells the system's mode at each registration; the station scans and runs
	// games by it.
	s.interlinkService.OnMode(s.applyMode)
	// The owner sees in the panel what the station runs on and what of it is not ready.
	if s.services.SessionService != nil {
		s.interlinkService.HealthFrom(func() link.Health {
			h := s.services.SessionService.Health()
			return link.Health{Versions: h.Versions, Problems: h.Problems}
		})
	}
	// Try to register station
	stationName, err := s.interlinkService.RegisterStation(s.ctx, location)
	if err != nil {
		if !isDev {
			s.cancel()
			return false, apperror.Wrap(err, ErrFailedToRegisterStation)
		}

		log.WarnContext(ctx, "failed to register with Hub (dev mode, continuing without Hub)",
			slog.Any("error", err),
			slog.String("env", s.env))
		log.InfoContext(ctx, "🔧 station running in STANDALONE mode:",
			slog.String("debug_api", "available"),
			slog.String("monitoring", "available"),
			slog.String("scanner", "available"),
			slog.String("hub_connection", "disabled"))

		return false, nil
	}

	s.name = stationName

	// A hub that saw the station disconnect has dropped its games: send them again.
	s.interlinkService.OnReconnect(s.ReportLibrary)

	s.interlinkService.Start(s.ctx, s.taskSendCh, s.commandRecvCh, s.commandSendCh, s.signalSendCh, s.signalRecvCh)

	return true, nil
}

// WithLocation sets how the station learns its place.
func (s *Station) WithLocation(l link.Locator) *Station {
	s.locator = l
	return s
}

// Stop stops the station node.
func (s *Station) Stop() error {
	if s.cancel != nil {
		s.cancel()
	}

	s.stopSignals()
	// Every writer stops before the channels close.
	s.interlinkService.Wait()
	s.wg.Wait()
	// Now it's safe to close channels - no more writers
	close(s.taskSendCh)
	close(s.commandRecvCh)
	close(s.commandSendCh)
	close(s.signalRecvCh)

	return nil
}

// reportEndedSessions forwards the ended sessions to the hub as tasks. It runs under
// wg, which Stop waits for before closing taskSendCh.
func (s *Station) reportEndedSessions(ctx context.Context) {
	defer s.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case id := <-s.endedCh:
			select {
			case s.taskSendCh <- &link.Task{Type: link.TaskTypeSessionEnded, Payload: &link.SessionEndedPayload{SessionID: id}}:
			case <-ctx.Done():
				return
			}
		}
	}
}

// processSignals passes the answers and candidates of players, received from the hub,
// to the streams of their sessions.
func (s *Station) processSignals(ctx context.Context) {
	defer s.wg.Done()

	log := s.log.With(slog.String("op", "station.processSignals"))

	for {
		select {
		case <-ctx.Done():
			return

		case msg := <-s.signalRecvCh:
			signal := streaming.Signal{SessionID: msg.SessionID}
			switch msg.MessageType {
			case link.WrtcSignalMessageTypeAnswer:
				signal.Type = streaming.SignalAnswer
				signal.SDP = msg.Payload
			case link.WrtcSignalMessageTypeCandidate:
				signal.Type = streaming.SignalCandidate
				signal.Candidate = msg.Payload
				signal.SDPMid = msg.SDPMid
				signal.SDPMLineIndex = msg.SDPMLineIndex
			default:
				// The station creates the offer itself and never expects one.
				log.WarnContext(ctx, "ignoring unexpected signaling message",
					slog.String("session_id", msg.SessionID),
					slog.String("type", string(msg.MessageType)))

				continue
			}

			if err := s.services.SessionService.HandleSignal(signal); err != nil {
				log.WarnContext(ctx, "failed to handle signaling message",
					slog.String("session_id", msg.SessionID),
					slog.String("type", string(msg.MessageType)),
					slog.Any("error", err))
			}
		}
	}
}

// applyMode makes the station scan and run games in the system's mode.
func (s *Station) applyMode(ctx context.Context, m mode.Mode) {
	if s.services.SessionService != nil {
		s.services.SessionService.SetMode(m)
	}

	if s.services.ScannerService != nil {
		if err := s.services.ScannerService.SetMode(ctx, m); err != nil {
			s.log.ErrorContext(ctx, "failed to scan the games of the mode", slog.String("mode", string(m)), slog.Any("error", err))
		}
	}
}
