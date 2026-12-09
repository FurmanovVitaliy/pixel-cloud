package library

import (
	"fmt"
	"log/slog"
)

// CreateLocalScanner creates a local scanner.
func CreateLocalScanner(log *slog.Logger, config *SearchConfig, hashProvider HashProvider) (GameScanner, error) {
	// Convert config to scanner params
	targetExts := make(map[string]bool)
	for _, ext := range config.TargetExtensions {
		targetExts[ext] = true
	}

	excludedDirs := make(map[string]bool)
	for _, dir := range config.ExcludedDirs {
		excludedDirs[dir] = true
	}

	params := LocalScannerParams{
		Catalogs:         config.Catalogs,
		TargetNames:      config.TargetNames,
		TargetExts:       targetExts,
		ExcludedDirs:     excludedDirs,
		MaxParallelScans: config.MaxParallelScans,
	}

	scanner, err := NewLocalScanner(log, params, hashProvider)
	if err != nil {
		return nil, fmt.Errorf("failed to create local scanner: %w", err)
	}

	return scanner, nil
}

// CreateGameProcessor creates a game processor.
func CreateGameProcessor(log *slog.Logger) GameProcessor {
	return NewGameProcessor(log)
}
