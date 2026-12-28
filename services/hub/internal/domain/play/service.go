package play

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stats"
)

// IdentityGenerator generates session IDs.
type IdentityGenerator interface {
	GenerateID() string
}

// PlayerStats keeps what players played and hosted.
type PlayerStats interface {
	Record(ctx context.Context, session stats.Session) error
	Get(ctx context.Context, userID int64) (stats.Summary, error)
}

// Service orchestrates player play sessions, signaling, Steam ownership, saves grants, and
// owner admin operations.
type Service struct {
	log               *slog.Logger
	mode              Mode
	library           *library.Service
	metadata          *stations.MetadataService
	commands          *stations.CommandService
	lifecycle         *stations.Lifecycle
	sessions          SessionRouter
	players           PlayerVerifier
	steamLibraries    SteamLibraries
	steamAchievements SteamAchievements
	identy            IdentityGenerator
	grants            *saves.Grants
	locker            PlayerLocker

	stationCerts  func(ctx context.Context, address string) ([]byte, error)
	stats         PlayerStats
	stationOwners func(ctx context.Context, address string) (int64, error)
	plays         CallLimit
}

// NewService creates a play service.
func NewService(
	log *slog.Logger,
	lib *library.Service,
	metadata *stations.MetadataService,
	commands *stations.CommandService,
	lifecycle *stations.Lifecycle,
	sessions SessionRouter,
	identy IdentityGenerator,
	players PlayerVerifier,
	grants *saves.Grants,
) *Service {
	if grants == nil {
		grants = saves.NewGrants()
	}

	return &Service{
		log:       log,
		mode:      ModeCircle,
		library:   lib,
		metadata:  metadata,
		commands:  commands,
		lifecycle: lifecycle,
		sessions:  sessions,
		identy:    identy,
		players:   players,
		grants:    grants,
		locker:    newMemLocker(),
	}
}

// WithMode sets the system mode (circle or steam).
func (s *Service) WithMode(mode Mode) *Service {
	s.mode = mode
	s.library.SteamMode(mode == ModeSteam)

	return s
}

// Mode returns the system mode.
func (s *Service) Mode() Mode {
	return s.mode
}

// WithPlayLimit bounds how often each player may bind.
func (s *Service) WithPlayLimit(plays CallLimit) *Service {
	s.plays = plays
	return s
}

// WithStationCerts makes the hub attach the station's StationCert on each offer.
func (s *Service) WithStationCerts(certs func(ctx context.Context, address string) ([]byte, error)) *Service {
	s.stationCerts = certs
	return s
}

// WithLocker sets the distributed lock for player bind and session phase operations.
func (s *Service) WithLocker(locker PlayerLocker) *Service {
	if locker != nil {
		s.locker = locker
	}

	return s
}

// WithStats configures session stats recording and station owner lookup.
func (s *Service) WithStats(st PlayerStats, owners func(ctx context.Context, address string) (int64, error)) *Service {
	s.stats = st
	s.stationOwners = owners

	return s
}

// VerifyPlayer identifies the logged-in player from credentials.
func (s *Service) VerifyPlayer(ctx context.Context, creds Credentials) (Player, error) {
	return s.authorize(ctx, creds)
}

// LoginAlive reports whether the player's login session still holds.
func (s *Service) LoginAlive(ctx context.Context, userID int64, session string) (bool, error) {
	if s == nil || s.players == nil {
		return false, nil
	}

	return s.players.LoginAlive(ctx, userID, session)
}

// MyStats returns the logged-in player's stats.
func (s *Service) MyStats(ctx context.Context, creds Credentials) (stats.Summary, error) {
	player, err := s.authorize(ctx, creds)
	if err != nil {
		return stats.Summary{}, err
	}

	if s.stats == nil {
		return stats.Summary{Badges: stats.Badges(stats.Summary{})}, nil
	}

	return s.stats.Get(ctx, player.UserID)
}

func (s *Service) authorize(ctx context.Context, creds Credentials) (Player, error) {
	if creds.AccessToken == "" || creds.SessionID == "" {
		return Player{}, ErrUnauthenticated
	}

	return s.players.VerifyPlayer(ctx, creds)
}

func (s *Service) lockPlayer(ctx context.Context, userID int64) (func(), error) {
	return s.locker.Lock(ctx, fmt.Sprintf("player:%d", userID))
}

func (s *Service) lockSession(ctx context.Context, sessionID string) (func(), error) {
	return s.locker.Lock(ctx, "session:"+sessionID)
}

type memLocker struct {
	locks sync.Map
}

func newMemLocker() *memLocker {
	return &memLocker{}
}

func (l *memLocker) Lock(_ context.Context, key string) (func(), error) {
	value, _ := l.locks.LoadOrStore(key, &sync.Mutex{})
	mu := value.(*sync.Mutex) //nolint:errcheck,forcetypeassert // locks holds only *sync.Mutex
	mu.Lock()

	return mu.Unlock, nil
}

// RecordClosedSession persists a closed session to stats (used by SessionRouter OnClosed).
func RecordClosedSession(log *slog.Logger, st PlayerStats, closed stations.ClosedSession) {
	if st == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := st.Record(ctx, stats.Session{
		PlayerID: closed.PlayerID,
		HostID:   closed.HostID,
		GameID:   closed.GameID,
		Played:   closed.Played,
		EndedAt:  closed.EndedAt,
	}); err != nil {
		log.Error("failed to record a closed session", slog.Any("error", err))
	}
}
