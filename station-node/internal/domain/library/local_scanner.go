package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sahilm/fuzzy"
)

// Score constants for game candidate ranking.
const (
	ScoreNameExact   = 22
	ScoreNameFuzzy   = 8
	ScoreSizeMatch   = 4
	ScoreExeWithPpdb = 4
	ScoreLevMatch80  = 8
	ScoreLevMatch60  = 6
	ScoreLevMatch40  = 4
	ScoreLevMatch20  = 2
)

// LocalScannerParams represents local scanner parameters.
type LocalScannerParams struct {
	Catalogs         []string
	TargetNames      []string
	TargetExts       map[string]bool
	ExcludedDirs     map[string]bool
	MaxParallelScans int
	ScoreThreshold   int
}

// gameCandidate represents a potential game executable.
type gameCandidate struct {
	name       string
	path       string
	extension  string
	size       int64
	matchScore int
}

// gameDirectory represents a directory containing game candidates.
type gameDirectory struct {
	name          string
	path          string
	candidates    []gameCandidate
	bestCandidate gameCandidate
}

// localScanner implements GameScanner interface.
type localScanner struct {
	log            *slog.Logger
	params         LocalScannerParams
	hashProvider   HashProvider
	enabled        bool
	scanInProgress atomic.Bool
	parallelSem    chan struct{}
}

// NewLocalScanner creates a new local scanner.
func NewLocalScanner(log *slog.Logger, params LocalScannerParams, hashProvider HashProvider) (*localScanner, error) { //nolint:revive // unexported-return: CreateLocalScanner hands it out as a GameScanner
	// Validate catalog paths
	for _, catalog := range params.Catalogs {
		if _, err := os.Stat(catalog); err != nil {
			return nil, fmt.Errorf("invalid catalog path %s: %w", catalog, err)
		}
	}

	return &localScanner{
		log:          log,
		params:       params,
		hashProvider: hashProvider,
		enabled:      true,
		parallelSem:  make(chan struct{}, params.MaxParallelScans),
	}, nil
}

// Name returns the scanner name.
func (s *localScanner) Name() string {
	return "local_scanner"
}

// IsEnabled returns whether the scanner is enabled.
func (s *localScanner) IsEnabled() bool {
	return s.enabled
}

// CheckForChanges checks if there are changes in the directories.
func (s *localScanner) CheckForChanges(ctx context.Context) (bool, string, error) {
	op := "localScanner.CheckForChanges"
	log := s.log.With(slog.String("op", op))

	hash, err := DirectoriesHashRecord(s.params.Catalogs)
	if err != nil {
		return false, "", fmt.Errorf("failed to calculate hash: %w", err)
	}

	catalogsHash := HashRecord{
		ID:   "local_scanner_hash",
		Hash: hash,
	}

	prevHash, err := s.hashProvider.GetGlobalHash(ctx)

	switch {
	case errors.Is(err, ErrHashNotFound):
		log.InfoContext(ctx, "initializing new hash")

		if upsertErr := s.hashProvider.UpsertGlobalHash(ctx, catalogsHash); upsertErr != nil {
			return false, "", fmt.Errorf("hash init failed: %w", upsertErr)
		}

		return true, hash, nil
	case err != nil:
		return false, "", fmt.Errorf("hash check failed: %w", err)
	}

	if catalogsHash.Hash == prevHash.Hash {
		log.DebugContext(ctx, "no changes detected", slog.String("hash", prevHash.Hash), slog.String("new_hash", hash))
		return false, prevHash.Hash, nil
	}

	if err := s.hashProvider.UpsertGlobalHash(ctx, catalogsHash); err != nil {
		return false, prevHash.Hash, fmt.Errorf("hash update failed: %w", err)
	}

	log.InfoContext(ctx, "changes detected",
		slog.String("old_hash", prevHash.Hash),
		slog.String("new_hash", hash),
	)

	return true, hash, nil
}

// Scan scans for games in the configured directories.
func (s *localScanner) Scan(ctx context.Context) ([]*Game, error) {
	op := "localScanner.Scan"
	log := s.log.With(slog.String("op", op))

	if !s.scanInProgress.CompareAndSwap(false, true) {
		return nil, errors.New("scan already in progress")
	}
	defer s.scanInProgress.Store(false)

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	log.InfoContext(ctx, "starting local games scan")
	defer log.InfoContext(ctx, "local scan completed")

	gameDirectories := s.findGameDirectories(ctx)
	if len(gameDirectories) == 0 {
		log.WarnContext(ctx, "no game directories found")
		return nil, nil
	}

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		games []*Game
	)

	for _, dir := range gameDirectories {
		select {
		case <-ctx.Done():
			log.WarnContext(ctx, "scan interrupted")
			return games, ctx.Err()
		case s.parallelSem <- struct{}{}:
		}

		wg.Add(1)

		go func(dir gameDirectory) {
			defer func() {
				<-s.parallelSem
				wg.Done()
			}()

			s.processDirectory(ctx, &dir)

			// A directory with no file of the game's kinds holds no game.
			if len(dir.candidates) > 0 && dir.bestCandidate.matchScore >= s.params.ScoreThreshold {
				game := s.createGameFromCandidate(dir)

				mu.Lock()

				games = append(games, game)
				mu.Unlock()
			}
		}(dir)
	}

	wg.Wait()

	return games, nil
}

// findGameDirectories finds potential game directories.
func (s *localScanner) findGameDirectories(ctx context.Context) []gameDirectory {
	var directories []gameDirectory

	for _, catalog := range s.params.Catalogs {
		catalog = filepath.Clean(catalog)

		entries, err := os.ReadDir(catalog)
		if err != nil {
			s.log.WarnContext(ctx, "catalog scan failed",
				slog.String("catalog", catalog),
				slog.Any("error", err),
			)

			continue
		}

		for _, entry := range entries {
			if entry.IsDir() && s.isValidDirectory(entry.Name()) {
				directories = append(directories, gameDirectory{
					name: entry.Name(),
					path: filepath.Join(catalog, entry.Name()),
				})
			}
		}
	}

	return directories
}

// processDirectory processes a single game directory.
func (s *localScanner) processDirectory(ctx context.Context, dir *gameDirectory) {
	op := "localScanner.processDirectory"
	log := s.log.With(
		slog.String("op", op),
		slog.String("path", dir.path),
	)

	log.DebugContext(ctx, "scanning directory")

	s.findGameCandidates(ctx, dir)

	if len(dir.candidates) == 0 {
		log.DebugContext(ctx, "no candidates found")
		return
	}

	s.scoreCandidates(dir)
	s.chooseBestCandidate(dir)
}

// findGameCandidates finds executable candidates in a directory.
func (s *localScanner) findGameCandidates(ctx context.Context, dir *gameDirectory) {
	op := "localScanner.findGameCandidates"
	log := s.log.With(
		slog.String("op", op),
		slog.String("path", dir.path),
	)

	err := filepath.WalkDir(dir.path, func(path string, d fs.DirEntry, err error) error {
		select {
		case <-ctx.Done():
			return fs.SkipAll
		default:
		}

		if err != nil {
			if os.IsPermission(err) {
				log.WarnContext(ctx, "permission denied", slog.String("path", path))
				return fs.SkipDir
			}

			return err
		}

		if d.IsDir() || !s.isTargetExtension(path) {
			return nil
		}

		info, err := d.Info()
		if err != nil { //coverage:ignore a file removed between the walk reading its directory and this
			log.WarnContext(ctx, "failed to get file info", slog.String("path", path), slog.Any("error", err))
			return nil
		}

		ext := filepath.Ext(path)
		name := strings.TrimSuffix(d.Name(), ext)

		dir.candidates = append(dir.candidates, gameCandidate{
			name:      name,
			path:      path,
			extension: ext,
			size:      info.Size(),
		})

		return nil
	})

	if err != nil && !errors.Is(err, context.Canceled) {
		log.WarnContext(ctx, "directory scan failed", slog.Any("error", err))
	}
}

// scoreCandidates scores all candidates in a directory.
func (s *localScanner) scoreCandidates(dir *gameDirectory) {
	var maxSize int64

	for i := range dir.candidates {
		candidate := &dir.candidates[i]
		candidate.matchScore += s.calculateSizeScore(candidate.size, &maxSize)
		candidate.matchScore += s.calculateExeScore(*candidate)
		candidate.matchScore += s.calculateNameScore(dir, candidate)
	}
}

// calculateSizeScore calculates score based on file size.
func (s *localScanner) calculateSizeScore(size int64, maxSize *int64) int {
	if size > *maxSize {
		*maxSize = size
		return ScoreSizeMatch
	}

	return 0
}

// calculateExeScore calculates score for executable files.
func (s *localScanner) calculateExeScore(candidate gameCandidate) int {
	if candidate.extension == ".exe" {
		// Check for .pdb file (debugging symbols)
		if _, err := os.Stat(candidate.path + ".pdb"); err == nil {
			return ScoreExeWithPpdb
		}
	}

	return 0
}

// calculateNameScore calculates score based on name matching.
func (s *localScanner) calculateNameScore(dir *gameDirectory, candidate *gameCandidate) int {
	score := 0
	cleanName := NamePrettifier(candidate.name)

	// Check for exact launcher match
	if cleanName == "launcher" {
		score += ScoreNameExact
		candidate.name = dir.name
	}

	// Check for fuzzy matches against target names
	matches := fuzzy.Find(cleanName, s.params.TargetNames)
	if len(matches) > 0 {
		candidate.name = s.params.TargetNames[matches[0].Index]
		score += ScoreNameFuzzy
	}

	// Calculate Levenshtein distance match
	levMatch := LevenshteinDistanceInPercent(cleanName, NamePrettifier(dir.name))
	switch {
	case levMatch > 80:
		score += ScoreLevMatch80
	case levMatch > 60:
		score += ScoreLevMatch60
	case levMatch > 40:
		score += ScoreLevMatch40
	case levMatch > 20:
		score += ScoreLevMatch20
	}

	return score
}

// chooseBestCandidate selects the best candidate of the directory, which has one at least.
func (s *localScanner) chooseBestCandidate(dir *gameDirectory) {
	bestIdx := 0

	for i := 1; i < len(dir.candidates); i++ {
		current := &dir.candidates[i]
		best := &dir.candidates[bestIdx]

		if current.matchScore > best.matchScore ||
			(current.matchScore == best.matchScore && current.size > best.size) {
			bestIdx = i
		}
	}

	dir.bestCandidate = dir.candidates[bestIdx]
}

// createGameFromCandidate creates a Game model from the best candidate.
func (s *localScanner) createGameFromCandidate(dir gameDirectory) *Game {
	return &Game{
		Name:     NamePrettifier(dir.bestCandidate.name),
		Folder:   NamePrettifier(dir.name),
		Path:     dir.bestCandidate.path,
		Platform: PlatformByExtantion(dir.bestCandidate.extension),
	}
}

// isValidDirectory checks if a directory name is valid (not excluded).
func (s *localScanner) isValidDirectory(name string) bool {
	return !s.params.ExcludedDirs[strings.ToLower(name)]
}

// isTargetExtension checks if a file has a target extension.
func (s *localScanner) isTargetExtension(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return s.params.TargetExts[ext]
}
