package stations

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

// Registry persists station ownership leases and addresses across hub instances.
type Registry interface {
	Register(ctx context.Context, station Station, instanceID string) error
	RenewLease(ctx context.Context, stationID, instanceID string) error
	HasOwner(ctx context.Context, stationID string) (bool, error)
	Owner(ctx context.Context, stationID string) (string, bool, error)
	Address(ctx context.Context, stationID string) (string, bool, error)
	SetDetached(ctx context.Context, stationID string, detached bool, generation uint64) error
	DetachedAt(ctx context.Context, address string) (map[string]uint64, error)
	Unregister(ctx context.Context, stationID string) error
}

// LibraryUpdater updates the library's station-game links when a station reports or leaves.
type LibraryUpdater interface {
	Resolve(ctx context.Context, stationID string, games []library.ReportedGame) (library.Resolved, error)
	SetStationGames(ctx context.Context, stationID string, games []library.StationGame, keepUnreported bool) error
	DropStation(ctx context.Context, stationID string) (int, error)
}

// NameGenerator generates station names on registration.
type NameGenerator interface {
	GenerateName() string
}

// RegisterRequest carries what a station reports when it registers.
type RegisterRequest struct {
	Address  string
	Timezone string
	Country  string
	Region   string
	City     string
	Lat      float64
	Lon      float64

	CPULoad     float32
	RAMLoad     float32
	GPULoad     float32
	NetworkLoad float32
	PlayerSlots uint32

	Versions map[string]string
	Problems []string
}

// StationMessageType identifies an inbound message on the station's StreamData.
type StationMessageType string

// Station message types sent over StreamData.
const (
	StationMessageTypeTask            StationMessageType = "task"
	StationMessageTypeCommandResponse StationMessageType = "command_response"
)

// TaskType identifies a task message sent by a station.
type TaskType string

// Task types carried inside a StationMessageTypeTask message.
const (
	TaskTypeGames        TaskType = "games"
	TaskTypeLoad         TaskType = "load"
	TaskTypeSessionEnded TaskType = "session_ended"
)

// ReportedGames carries a station's library report.
type ReportedGames struct {
	Games []library.ReportedGame
	Hash  string
}

// StationMessage is an inbound message from a station's StreamData.
type StationMessage struct {
	MessageType     StationMessageType
	TaskType        TaskType
	GamesData       *ReportedGames
	LoadData        *Load
	EndedSessionID  string
	CommandResponse *CommandResponse
}

var (
	// ErrForeignStation means the caller names a station that registered from another address.
	ErrForeignStation = apperror.New("station-service", "SS-039", "the station registered from another address")
	// ErrInvalidMessageData means a station sent nil or out-of-range message fields.
	ErrInvalidMessageData = apperror.New("station-service", "SS-040", "invalid message data")
	// ErrUnknownMessageType means a station sent an unknown message type.
	ErrUnknownMessageType = apperror.New("station-service", "SS-041", "unknown message type")
	// ErrUnknownTaskType means a station sent an unknown task type.
	ErrUnknownTaskType = apperror.New("station-service", "SS-042", "unknown task type")
)

const (
	defaultForgetStationAfter = 5 * time.Minute
	disconnectTimeout         = 10 * time.Second
	maxHealthItems            = 16
	maxHealthText             = 256
)

// Lifecycle manages station registration, streams, heartbeats/leases, disconnect cleanup,
// and inbound station messages.
type Lifecycle struct {
	log                *slog.Logger
	instanceID         string
	metadata           *MetadataService
	commands           *CommandService
	signaling          *SignalingService
	library            LibraryUpdater
	names              NameGenerator
	registry           Registry
	forgetStationAfter time.Duration

	onSessionEnded        func(ctx context.Context, stationID, sessionID string)
	onStationUnregistered func(ctx context.Context, stationID string)

	sweepMu      sync.Mutex
	lostStations map[string]bool
}

// NewLifecycle creates a station lifecycle service.
func NewLifecycle(
	log *slog.Logger,
	instanceID string,
	metadata *MetadataService,
	commands *CommandService,
	signaling *SignalingService,
	lib LibraryUpdater,
	names NameGenerator,
) *Lifecycle {
	return &Lifecycle{
		log:                log,
		instanceID:         instanceID,
		metadata:           metadata,
		commands:           commands,
		signaling:          signaling,
		library:            lib,
		names:              names,
		forgetStationAfter: defaultForgetStationAfter,
	}
}

// WithRegistry attaches a Redis-backed station registry for multi-instance hub.
func (l *Lifecycle) WithRegistry(reg Registry) *Lifecycle {
	l.registry = reg
	return l
}

// ForgetStationsAfter sets how long a disconnected station stays known.
func (l *Lifecycle) ForgetStationsAfter(d time.Duration) *Lifecycle {
	l.forgetStationAfter = d
	return l
}

// OnSessionEnded sets the callback invoked when a station reports a session has ended.
func (l *Lifecycle) OnSessionEnded(fn func(ctx context.Context, stationID, sessionID string)) *Lifecycle {
	l.onSessionEnded = fn
	return l
}

// OnStationUnregistered sets the callback invoked when a station is forgotten.
func (l *Lifecycle) OnStationUnregistered(fn func(ctx context.Context, stationID string)) *Lifecycle {
	l.onStationUnregistered = fn
	return l
}

// RegisterStation registers a station and returns its generated ID.
func (l *Lifecycle) RegisterStation(ctx context.Context, req RegisterRequest) (string, error) {
	log := l.log.With(slog.String("op", "stations.RegisterStation"))

	station := NewStation(
		l.names.GenerateName(),
		Geo{Country: req.Country, Region: req.Region, City: req.City, Timezone: req.Timezone, Lon: req.Lon, Lat: req.Lat},
		Load{CPU: req.CPULoad, RAM: req.RAMLoad, GPU: req.GPULoad, NET: req.NetworkLoad, PlayerSlots: req.PlayerSlots},
		[]Game{},
		"",
	)
	station.Address = req.Address
	station.ConnectedAt = time.Now()
	station.Health = boundHealth(req.Versions, req.Problems)

	for oldID, generation := range l.commands.DetachedAt(req.Address) {
		if l.commands.UnregisterIfStillDetached(ctx, oldID, generation) {
			l.forgetStation(ctx, oldID)
			log.InfoContext(ctx, "the station's previous registration is forgotten", slog.String("previous_station_id", oldID))
		}
	}

	if l.registry != nil {
		if detached, err := l.registry.DetachedAt(ctx, req.Address); err == nil {
			for oldID := range detached {
				if l.commands.HasStation(oldID) {
					continue
				}

				_ = l.DisconnectStation(ctx, oldID)
				l.forgetStation(ctx, oldID)
				log.InfoContext(ctx, "the station's previous registration on another hub is forgotten", slog.String("previous_station_id", oldID))
			}
		}
	}

	if err := l.metadata.AddSatation(ctx, station); err != nil {
		log.ErrorContext(ctx, "failed to register station", slog.Any("error", err))
		return "", apperror.Wrap(err, ErrStationRegistrationFailed)
	}

	if l.registry != nil {
		if err := l.registry.Register(ctx, station, l.instanceID); err != nil {
			log.ErrorContext(ctx, "failed to register station in registry", slog.Any("error", err))
			return "", apperror.Wrap(err, ErrStationRegistrationFailed)
		}
	}

	if err := l.commands.RegisterStation(ctx, station); err != nil { //coverage:ignore CommandService.RegisterStation always returns nil
		log.ErrorContext(ctx, "failed to register station", slog.Any("error", err))
		return "", apperror.Wrap(err, ErrStationRegistrationFailed)
	}

	log.InfoContext(ctx, "station registered successfully", slog.String("station_id", station.ID))

	return station.ID, nil
}

// CheckStationCaller checks whether a caller at address may act as stationID.
func (l *Lifecycle) CheckStationCaller(ctx context.Context, stationID, address string) error {
	if l.commands.HasStation(stationID) {
		if !l.commands.StationAt(stationID, address) {
			return ErrForeignStation
		}

		return nil
	}

	if l.registry != nil {
		regAddr, ok, err := l.registry.Address(ctx, stationID)
		if err == nil && ok {
			if address == "" || regAddr != address {
				return ErrForeignStation
			}

			return nil
		}
	}

	return ErrStationNotFound
}

// StationAddress returns the tunnel address stationID registered from, checking local
// memory first and falling back to the shared registry.
func (l *Lifecycle) StationAddress(ctx context.Context, stationID string) string {
	if addr := l.commands.StationAddress(stationID); addr != "" {
		return addr
	}

	if l.registry != nil {
		if addr, ok, err := l.registry.Address(ctx, stationID); err == nil && ok {
			return addr
		}
	}

	return ""
}

// SetStationCommandChannel sets the channel commands to the station are sent to.
func (l *Lifecycle) SetStationCommandChannel(ctx context.Context, stationID string, ch chan<- *CommandMessage) error {
	if err := l.commands.SetStationCommandChannel(ctx, stationID, ch); err != nil {
		l.log.ErrorContext(ctx, "failed to set station command channel", slog.String("station_id", stationID), slog.Any("error", err))
		return err
	}

	if l.registry != nil {
		_ = l.registry.SetDetached(ctx, stationID, false, 0)
		_ = l.registry.RenewLease(ctx, stationID, l.instanceID)
	}

	return nil
}

// ClearStationCommandChannel detaches the command channel of a station stream that ended.
func (l *Lifecycle) ClearStationCommandChannel(stationID string, ch chan<- *CommandMessage) bool {
	generation, detached := l.commands.ClearStationCommandChannel(stationID, ch)
	if !detached {
		return false
	}

	if l.registry != nil {
		_ = l.registry.SetDetached(context.Background(), stationID, true, generation)
	}

	time.AfterFunc(l.forgetStationAfter, func() {
		ctx := context.Background()
		if l.commands.UnregisterIfStillDetached(ctx, stationID, generation) {
			l.forgetStation(ctx, stationID)
		}
	})

	return true
}

func (l *Lifecycle) forgetStation(ctx context.Context, stationID string) {
	l.signaling.UnregisterStation(ctx, stationID)

	if l.onStationUnregistered != nil {
		l.onStationUnregistered(ctx, stationID)
	}

	if l.registry != nil {
		_ = l.registry.Unregister(ctx, stationID)
	}
}

// MarkStationConnected records that the station's command stream is attached.
func (l *Lifecycle) MarkStationConnected(ctx context.Context, stationID string) error {
	geo, _ := l.commands.StationGeo(stationID)
	return l.metadata.MarkConnected(ctx, Station{ID: stationID, Geo: geo})
}

// DisconnectStation cleans up after the station's stream has ended.
func (l *Lifecycle) DisconnectStation(ctx context.Context, stationID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), disconnectTimeout)
	defer cancel()

	log := l.log.With(slog.String("op", "stations.DisconnectStation"), slog.String("station_id", stationID))

	if l.library != nil {
		if games, err := l.library.DropStation(ctx, stationID); err != nil {
			log.WarnContext(ctx, "failed to drop station games", slog.Any("error", err))
		} else if games > 0 {
			log.InfoContext(ctx, "station removed from games", slog.Int("games_count", games))
		}
	}

	if err := l.metadata.RemoveStation(ctx, stationID); err != nil {
		log.ErrorContext(ctx, "failed to disconnect station", slog.Any("error", err))
		return err
	}

	log.InfoContext(ctx, "station successfully disconnected")

	return nil
}

// DropStaleStations removes stations recorded in Redis that have no live hub owner (or were
// owned by this same instanceID before a restart).
func (l *Lifecycle) DropStaleStations(ctx context.Context) error {
	log := l.log.With(slog.String("op", "stations.DropStaleStations"))

	stationIDs, err := l.metadata.ListStations(ctx)
	if err != nil {
		return err
	}

	var errs []error

	dropped := 0

	for _, stationID := range stationIDs {
		if l.registry != nil {
			owner, hasOwner, ownerErr := l.registry.Owner(ctx, stationID)
			if ownerErr == nil && hasOwner && owner != l.instanceID {
				continue
			}
		}

		if err := l.DisconnectStation(ctx, stationID); err != nil {
			errs = append(errs, err)
			continue
		}

		if l.registry != nil {
			_ = l.registry.Unregister(ctx, stationID)
		}

		dropped++
	}

	log.InfoContext(ctx, "stale stations removed", slog.Int("count", dropped))

	return errors.Join(errs...)
}

// HasLiveStations reports whether any station in Redis currently has a live owner.
func (l *Lifecycle) HasLiveStations(ctx context.Context) bool {
	if l.registry == nil {
		return false
	}

	stationIDs, err := l.metadata.ListStations(ctx)
	if err != nil {
		return false
	}

	for _, id := range stationIDs {
		if has, err := l.registry.HasOwner(ctx, id); err == nil && has {
			return true
		}
	}

	return false
}

// WatchLostStations sweeps stations Redis keeps that have no live owner, every interval.
func (l *Lifecycle) WatchLostStations(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.SweepLostStations(ctx)
		}
	}
}

// SweepLostStations removes stations in Redis that have neither a local connection nor a live
// lease in the registry.
func (l *Lifecycle) SweepLostStations(ctx context.Context) {
	log := l.log.With(slog.String("op", "stations.SweepLostStations"))

	stationIDs, err := l.metadata.ListStations(ctx)
	if err != nil {
		log.WarnContext(ctx, "failed to list the stations", slog.Any("error", err))
		return
	}

	l.sweepMu.Lock()
	defer l.sweepMu.Unlock()

	missing := map[string]bool{}

	for _, stationID := range stationIDs {
		if l.commands.HasStation(stationID) {
			continue
		}

		if l.registry != nil {
			if hasOwner, err := l.registry.HasOwner(ctx, stationID); err == nil && hasOwner {
				continue
			}
		}

		if !l.lostStations[stationID] {
			missing[stationID] = true
			continue
		}

		if err := l.DisconnectStation(ctx, stationID); err != nil {
			missing[stationID] = true
			log.WarnContext(ctx, "failed to remove a lost station", slog.String("station_id", stationID), slog.Any("error", err))

			continue
		}

		l.forgetStation(ctx, stationID)
		log.InfoContext(ctx, "lost station removed", slog.String("station_id", stationID))
	}

	l.lostStations = missing
}

// WatchLeases periodically renews Redis ownership leases for all stations registered locally.
func (l *Lifecycle) WatchLeases(ctx context.Context, every time.Duration) {
	if l.registry == nil {
		return
	}

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			list := l.commands.Stations()
			for i := range list {
				if err := l.registry.RenewLease(ctx, list[i].ID, l.instanceID); err != nil {
					l.log.WarnContext(ctx, "failed to renew station lease", slog.String("station_id", list[i].ID), slog.Any("error", err))
				}
			}
		}
	}
}

// RegisterStationForSignaling registers a station in the signaling service.
func (l *Lifecycle) RegisterStationForSignaling(ctx context.Context, stationName string) error {
	if !l.commands.HasStation(stationName) {
		return ErrStationNotFound
	}

	return l.signaling.RegisterStation(ctx, stationName)
}

// GetStationSignalingOutputChannel returns the multiplexed signaling output channel for a station.
func (l *Lifecycle) GetStationSignalingOutputChannel(stationName string) (chan *WebRTCSignalingMessage, error) {
	conn, err := l.signaling.GetStationConnection(stationName)
	if err != nil {
		return nil, err
	}

	return conn.StationOutputCh, nil
}

// ProcessStationMessage routes an inbound message from a station.
func (l *Lifecycle) ProcessStationMessage(ctx context.Context, stationID string, msg StationMessage) error {
	log := l.log.With(
		slog.String("op", "stations.ProcessStationMessage"),
		slog.String("station_id", stationID),
		slog.String("message_type", string(msg.MessageType)),
	)

	switch msg.MessageType {
	case StationMessageTypeTask:
		return l.processTaskMessage(ctx, log, stationID, msg)
	case StationMessageTypeCommandResponse:
		if msg.CommandResponse == nil {
			log.ErrorContext(ctx, "command response is nil")
			return ErrInvalidMessageData
		}

		if err := l.commands.HandleCommandResponse(ctx, stationID, msg.CommandResponse); err != nil {
			log.ErrorContext(ctx, "failed to handle command response", slog.Any("error", err))
			return err
		}

		return nil
	default:
		log.WarnContext(ctx, "received unknown message type")
		return ErrUnknownMessageType
	}
}

func (l *Lifecycle) processTaskMessage(ctx context.Context, log *slog.Logger, stationID string, msg StationMessage) error {
	switch msg.TaskType {
	case TaskTypeGames:
		if msg.GamesData == nil {
			log.ErrorContext(ctx, "games data is nil")
			return ErrInvalidMessageData
		}

		return l.updateStationGames(ctx, log, stationID, *msg.GamesData)
	case TaskTypeLoad:
		if msg.LoadData == nil {
			log.ErrorContext(ctx, "load data is nil")
			return ErrInvalidMessageData
		}

		return l.updateStationLoad(ctx, log, stationID, *msg.LoadData)
	case TaskTypeSessionEnded:
		if l.onSessionEnded != nil {
			l.onSessionEnded(ctx, stationID, msg.EndedSessionID)
		}

		return nil
	default:
		log.WarnContext(ctx, "received unknown task type", slog.String("task_type", string(msg.TaskType)))
		return ErrUnknownTaskType
	}
}

func (l *Lifecycle) updateStationGames(ctx context.Context, log *slog.Logger, stationID string, req ReportedGames) error {
	resolved, err := l.library.Resolve(ctx, stationID, req.Games)
	if err != nil {
		return err
	}

	if err := l.metadata.UpdateLibraryHash(ctx, stationID, req.Hash); err != nil {
		log.ErrorContext(ctx, "failed to update station games", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUpdateGames)
	}

	if err := l.library.SetStationGames(ctx, stationID, resolved.Games, resolved.Partial); err != nil {
		log.ErrorContext(ctx, "failed to link station games", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUpdateGames)
	}

	log.InfoContext(ctx, "station games updated successfully",
		slog.Int("games_count", len(resolved.Games)), slog.Int("postponed", resolved.Postponed))

	return nil
}

func (l *Lifecycle) updateStationLoad(ctx context.Context, log *slog.Logger, stationID string, load Load) error {
	if load.CPU < 0 || load.CPU > 100 ||
		load.RAM < 0 || load.RAM > 100 ||
		load.GPU < 0 || load.GPU > 100 ||
		load.NET < 0 {
		log.WarnContext(ctx, "station load report out of range, dropped",
			slog.Float64("cpu", float64(load.CPU)), slog.Float64("ram", float64(load.RAM)),
			slog.Float64("gpu", float64(load.GPU)), slog.Float64("net", float64(load.NET)))

		return ErrInvalidMessageData
	}

	if err := l.metadata.UpdateStationLoad(ctx, stationID, load); err != nil {
		log.ErrorContext(ctx, "failed to set station load", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUpdateLoad)
	}

	return nil
}

// LocalStations returns stations currently registered with this hub process.
func (l *Lifecycle) LocalStations() []Station {
	return l.commands.Stations()
}

func boundHealth(versions map[string]string, problems []string) Health {
	h := Health{Versions: map[string]string{}}

	for k, v := range versions {
		if len(h.Versions) == maxHealthItems {
			break
		}

		h.Versions[cutText(k)] = cutText(v)
	}

	for _, p := range problems[:min(len(problems), maxHealthItems)] {
		h.Problems = append(h.Problems, cutText(p))
	}

	return h
}

func cutText(s string) string {
	if len(s) <= maxHealthText {
		return s
	}

	s = s[:maxHealthText]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}

	return s
}
