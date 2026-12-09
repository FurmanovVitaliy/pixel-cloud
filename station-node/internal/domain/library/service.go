package library

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

// Config is the config.
type Config struct {
	RescanInterval     time.Duration
	ParallelWorkers    int
	EnableLocalScanner bool
}

// SearchConfig is the search config.
type SearchConfig struct {
	Catalogs         []string
	TargetNames      []string
	TargetExtensions []string
	ExcludedDirs     []string
	MaxParallelScans int
	// SteamLibraries: the Steam installations or libraries the steam mode scans.
	SteamLibraries []string
}

// Service is the station's library of games: it scans the catalogs or the Steam libraries of the
// system's mode, keeps the games in memory with their hash, and scans again when they change.
type Service struct {
	log          *slog.Logger
	config       *Config
	searchConfig *SearchConfig
	// Dependencies
	hashProvider HashProvider
	gameProvider GameProvider

	// modes: the system's mode picks the scanners that run; rescanAll makes the
	// next scan replace the games even when no library changed, as after a change of mode.
	modes     *mode.Switch
	rescanAll atomic.Bool

	// Components
	scanners   []GameScanner
	processors []GameProcessor

	// State
	mu             sync.RWMutex
	scanInProgress atomic.Bool

	// Control
	ctx     context.Context //nolint:containedctx // the service's lifetime context
	cancel  context.CancelFunc
	ticker  *time.Ticker
	running bool
	// wg holds the service's goroutines, the loop and the scans it starts; Stop waits for them.
	wg         sync.WaitGroup
	workersSem chan struct{}
}

// New creates a scanner service with its scanners and processors.
// They are made here, not in Start: the station registers with the hub, and is told the mode
// to scan in (SetMode), while the services start side by side; a scan before Start found no
// scanners and gave the hub an empty library for an hour.
func New(
	log *slog.Logger,
	config *Config,
	searchConfig *SearchConfig,
	hashProvider HashProvider,
	gameProvider GameProvider,
) (*Service, error) {
	s := &Service{
		log:          log.With(slog.String("component", "library")),
		config:       config,
		searchConfig: searchConfig,
		hashProvider: hashProvider,
		gameProvider: gameProvider,
		modes:        mode.NewSwitch(),
		scanners:     make([]GameScanner, 0),
		processors:   make([]GameProcessor, 0),
		workersSem:   make(chan struct{}, config.ParallelWorkers),
	}

	if err := s.initializeComponents(); err != nil {
		return nil, fmt.Errorf("failed to initialize components: %w", err)
	}

	return s, nil
}

// Start starts the scanner service.
func (s *Service) Start(ctx context.Context) error {
	op := "scanner.ScannerService.Start"
	log := s.log.With(slog.String("op", op))

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return nil
	}

	s.ctx, s.cancel = context.WithCancel(ctx)
	s.ticker = time.NewTicker(s.config.RescanInterval)
	s.running = true

	s.wg.Go(s.monitorLoop)

	log.InfoContext(ctx, "scanner service started",
		slog.Duration("interval", s.config.RescanInterval),
		slog.Int("parallel_workers", s.config.ParallelWorkers),
		slog.Int("scanners_count", len(s.scanners)),
	)

	s.wg.Go(s.performScanAsync)

	return nil
}

// Stop stops the scanner service.
func (s *Service) Stop() error {
	op := "scanner.ScannerService.Stop"
	log := s.log.With(slog.String("op", op))

	s.mu.Lock()

	if !s.running {
		s.mu.Unlock()
		return nil
	}

	s.cancel()
	s.ticker.Stop()
	s.running = false
	s.mu.Unlock()

	// A scan that is running ends with the context; nothing writes the library after Stop.
	s.wg.Wait()

	log.Info("scanner service stopped")

	return nil
}

// GetGames returns all games with current hash.
func (s *Service) GetGames(ctx context.Context) ([]Game, string, error) {
	op := "scanner.ScannerService.GetGames"
	log := s.log.With(slog.String("op", op))

	// Check for changes first
	changed, hash, err := s.checkForChanges(ctx)
	if err != nil {
		log.ErrorContext(ctx, "failed to check for changes", slog.Any("error", err))
		return nil, "", err
	}

	if changed {
		log.InfoContext(ctx, "changes detected, triggering rescan")
		// The check above already took the change in: the scan must not look for it again.
		s.rescanAll.Store(true)

		if forceRescanErr := s.ForceRescan(ctx); forceRescanErr != nil {
			log.ErrorContext(ctx, "failed to force rescan", slog.Any("error", forceRescanErr))
		}
	}

	games, err := s.gameProvider.FindAll(ctx)
	if err != nil {
		log.ErrorContext(ctx, "failed to get games", slog.Any("error", err))
		return nil, "", err
	}

	return games, hash, nil
}

// GetGameByID returns game by ID.
func (s *Service) GetGameByID(ctx context.Context, id string) (Game, error) {
	return s.gameProvider.FindOne(ctx, id)
}

// ForceRescan forces a rescan.
func (s *Service) ForceRescan(ctx context.Context) error {
	op := "scanner.ScannerService.ForceRescan"
	log := s.log.With(slog.String("op", op))

	if !s.scanInProgress.CompareAndSwap(false, true) {
		// A scan is already running, e.g. the one Start launches: its result is as fresh as
		// a new one, so wait for it instead of failing the caller.
		log.InfoContext(ctx, "scan in progress, waiting for it")
		return s.waitForScan(ctx)
	}
	defer s.scanInProgress.Store(false)

	log.InfoContext(ctx, "starting forced rescan")

	return s.performScan(ctx)
}

// waitForScan returns when no scan is running any more.
func (s *Service) waitForScan(ctx context.Context) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for s.scanInProgress.Load() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}

	return nil
}

// Private methods

func (s *Service) initializeComponents() error {
	if err := s.initializeScanners(); err != nil {
		return fmt.Errorf("failed to initialize scanners: %w", err)
	}

	// The default processor checks and tidies each game.
	s.processors = append(s.processors, CreateGameProcessor(s.log))

	return nil
}

func (s *Service) initializeScanners() error {
	if s.config.EnableLocalScanner {
		scanner, err := CreateLocalScanner(s.log, s.searchConfig, s.hashProvider)
		if err != nil {
			return fmt.Errorf("failed to create local scanner: %w", err)
		}

		s.scanners = append(s.scanners, inMode(scanner, mode.Circle, s.modes))
	}

	if len(s.searchConfig.SteamLibraries) > 0 {
		scanner := NewSteamScanner(s.log, SteamScannerParams{Roots: s.searchConfig.SteamLibraries}, s.hashProvider)
		s.scanners = append(s.scanners, inMode(scanner, mode.Steam, s.modes))
	}

	return nil
}

// modeScanner runs its scanner only in its mode: the two modes' games never mix.
type modeScanner struct {
	GameScanner
	mode  mode.Mode
	modes *mode.Switch
}

func inMode(scanner GameScanner, m mode.Mode, modes *mode.Switch) GameScanner {
	return modeScanner{GameScanner: scanner, mode: m, modes: modes}
}

func (m modeScanner) IsEnabled() bool {
	return m.modes.Get() == m.mode && m.GameScanner.IsEnabled()
}

// SetMode makes the station scan in the system's mode. On a change the games are scanned
// again before it returns, and the other mode's games go even where nothing is found.
func (s *Service) SetMode(ctx context.Context, m mode.Mode) error {
	if !s.modes.Set(m) {
		return nil
	}

	s.log.InfoContext(ctx, "the mode changed, scanning again", slog.String("mode", string(m)))
	s.rescanAll.Store(true)

	for !s.scanInProgress.CompareAndSwap(false, true) {
		// A scan already running may have started in the old mode: this one follows it.
		if err := s.waitForScan(ctx); err != nil {
			return err
		}
	}
	defer s.scanInProgress.Store(false)

	return s.performScan(ctx)
}

func (s *Service) monitorLoop() {
	for {
		select {
		case <-s.ticker.C:
			s.performScanAsync()
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Service) performScanAsync() {
	if !s.scanInProgress.CompareAndSwap(false, true) {
		return
	}

	s.workersSem <- struct{}{}

	s.wg.Go(func() {
		defer func() {
			<-s.workersSem
			s.scanInProgress.Store(false)
		}()

		if err := s.performScan(s.ctx); err != nil {
			s.log.Error("scan failed", slog.Any("error", err))
		}
	})
}

func (s *Service) performScan(ctx context.Context) error {
	op := "scanner.ScannerService.performScan"
	log := s.log.With(slog.String("op", op))

	// Check for changes
	changed, hash, err := s.checkForChanges(ctx)
	if err != nil {
		return fmt.Errorf("failed to check for changes: %w", err)
	}

	if !changed && !s.rescanAll.Swap(false) {
		log.DebugContext(ctx, "no changes detected, skipping scan")
		return nil
	}

	log.InfoContext(ctx, "changes detected, starting scan")

	// Collect games from all scanners
	allGames := s.collectGames(ctx, log)

	// Process games
	for _, game := range allGames {
		s.prepareGame(ctx, log, game)
	}

	// The old games are replaced only now that the slow enrichment is over, and never all at
	// once: a report or a request during the scan sees the old list, not an empty one.
	if err := s.replaceGames(ctx, allGames); err != nil {
		return fmt.Errorf("failed to store the games: %w", err)
	}

	log.InfoContext(ctx, "scan completed",
		slog.Int("games_count", len(allGames)),
		slog.String("hash", hash),
	)

	return nil
}

// collectGames returns the games of the enabled scanners; a failed scanner is logged and
// left out.
func (s *Service) collectGames(ctx context.Context, log *slog.Logger) []*Game {
	var allGames []*Game

	for _, scanner := range s.scanners {
		if !scanner.IsEnabled() {
			continue
		}

		games, err := scanner.Scan(ctx)
		if err != nil {
			log.ErrorContext(ctx, "scanner failed",
				slog.String("scanner", scanner.Name()),
				slog.Any("error", err),
			)

			continue
		}

		allGames = append(allGames, games...)
	}

	return allGames
}

// prepareGame runs the processors on the game; a failure is logged.
func (s *Service) prepareGame(ctx context.Context, log *slog.Logger, game *Game) {
	// Process game
	for _, processor := range s.processors {
		if err := processor.Process(ctx, game); err != nil {
			log.ErrorContext(ctx, "processor failed",
				slog.String("processor", processor.Name()),
				slog.String("game", game.Name),
				slog.Any("error", err),
			)
		}
	}
}

func (s *Service) checkForChanges(ctx context.Context) (bool, string, error) {
	var (
		globalChanged bool
		combinedHash  strings.Builder
	)

	for _, scanner := range s.scanners {
		if !scanner.IsEnabled() {
			continue
		}

		changed, hash, err := scanner.CheckForChanges(ctx)
		if err != nil {
			return false, "", err
		}

		globalChanged = globalChanged || changed

		if combinedHash.Len() > 0 {
			combinedHash.WriteString("-")
		}

		combinedHash.WriteString(hash)
	}

	return globalChanged, combinedHash.String(), nil
}

// replaceGames stores the games and then deletes the ones stored before, so the collection
// is never empty while it changes; for a moment it holds both, which readers tolerate (the
// hub merges games by name). A game found at the path of a stored one keeps its ID: the hub
// starts games by the IDs of the list it last got, which may be an hour old.
func (s *Service) replaceGames(ctx context.Context, games []*Game) error {
	log := s.log.With(slog.String("op", "scanner.ScannerService.replaceGames"))

	old, err := s.gameProvider.FindAll(ctx)
	if err != nil {
		return fmt.Errorf("failed to read the stored games: %w", err)
	}

	idByPath := make(map[string]string, len(old))
	for i := range old {
		if old[i].Path != "" {
			idByPath[old[i].Path] = old[i].ID
		}
	}

	kept := make(map[string]bool, len(games))

	for _, game := range games {
		if id, ok := idByPath[game.Path]; ok && !kept[id] {
			game.ID = id
			kept[id] = true
		}

		if _, err := s.gameProvider.Create(ctx, *game); err != nil {
			log.ErrorContext(ctx, "failed to save game", slog.String("game", game.Name), slog.Any("error", err))
		}
	}

	for i := range old {
		game := &old[i]
		if kept[game.ID] {
			continue
		}

		if err := s.gameProvider.Delete(ctx, game.ID); err != nil {
			log.ErrorContext(ctx, "failed to delete an old game", slog.String("game", game.Name), slog.Any("error", err))
		}
	}

	return nil
}
