package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// SteamPlatform is the platform of a game of a Steam library: Steam knows whether it runs
// natively or through Proton.
const SteamPlatform = "steam"

// steamStateFullyInstalled is the bit of an app manifest's StateFlags of an installed app.
const steamStateFullyInstalled = 4

// maxManifestBytes caps an app manifest read; Steam's are a few kilobytes.
const maxManifestBytes = 1 << 20

// steamTools are the apps of a Steam library that are not games: compatibility tools,
// runtimes and redistributables Steam installs beside them.
var steamTools = map[uint32]bool{
	228980:  true, // Steamworks Common Redistributables
	1070560: true, // Steam Linux Runtime 1.0 (scout)
	1391110: true, // Steam Linux Runtime 2.0 (soldier)
	1628350: true, // Steam Linux Runtime 3.0 (sniper)
	1493710: true, // Proton Experimental
	2180100: true, // Proton Hotfix
	1826330: true, // Proton EasyAntiCheat Runtime
	1161040: true, // Proton BattlEye Runtime
}

var steamToolPrefixes = []string{"proton ", "steam linux runtime", "steamworks "}

// SteamScannerParams means the Steam installations or libraries the station's games are in.
type SteamScannerParams struct {
	Roots []string
}

// steamScanner finds the games installed in the station's Steam libraries: each
// with its app id, which the hub matches games by.
type steamScanner struct {
	log          *slog.Logger
	params       SteamScannerParams
	hashProvider HashProvider
}

// NewSteamScanner creates a scanner of the Steam libraries.
func NewSteamScanner(log *slog.Logger, params SteamScannerParams, hashProvider HashProvider) *steamScanner { //nolint:revive // unexported-return: the scanner service keeps it as a GameScanner
	return &steamScanner{log: log, params: params, hashProvider: hashProvider}
}

func (s *steamScanner) Name() string {
	return "steam_scanner"
}

func (s *steamScanner) IsEnabled() bool {
	return len(s.params.Roots) > 0
}

// libraries returns the Steam libraries: each root and the libraries its libraryfolders.vdf
// lists, without repeats.
func (s *steamScanner) libraries(ctx context.Context) []string {
	log := s.log.With(slog.String("op", "steamScanner.libraries"))
	seen := map[string]bool{}

	var libs []string

	add := func(path string) {
		path = filepath.Clean(path)
		if !seen[path] {
			seen[path] = true
			libs = append(libs, path)
		}
	}
	for _, root := range s.params.Roots {
		add(root)

		data, err := readSmall(filepath.Join(root, "steamapps", "libraryfolders.vdf"), maxManifestBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			log.WarnContext(ctx, "failed to read the Steam library list", slog.String("root", root), slog.Any("error", err))
			continue
		}

		folders, err := parseVDF(data)
		if err != nil {
			log.WarnContext(ctx, "failed to parse the Steam library list", slog.String("root", root), slog.Any("error", err))
			continue
		}

		list := folders.child("libraryfolders")
		if list == nil {
			continue
		}

		for _, key := range list.keys {
			// Old Steam wrote the path as the value; new Steam as a block with "path".
			entry := list.child(key)

			path := entry.value
			if entry.block != nil {
				path = entry.str("path")
			}

			if filepath.IsAbs(path) {
				add(path)
			}
		}
	}

	return libs
}

func (s *steamScanner) manifests(ctx context.Context) []string {
	var files []string

	for _, lib := range s.libraries(ctx) {
		// The library's path is the owner's and may hold [ or *: it is read, not matched as a pattern.
		entries, _ := os.ReadDir(filepath.Join(lib, "steamapps"))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "appmanifest_") && strings.HasSuffix(e.Name(), ".acf") {
				files = append(files, filepath.Join(lib, "steamapps", e.Name()))
			}
		}
	}

	sort.Strings(files)

	return files
}

// CheckForChanges compares the app manifests with the last scan: Steam rewrites a game's
// manifest when it installs, updates or removes it.
func (s *steamScanner) CheckForChanges(ctx context.Context) (bool, string, error) {
	sum := sha256.New()

	for _, file := range s.manifests(ctx) {
		info, err := os.Stat(file)
		if err != nil {
			continue
		}

		_, _ = fmt.Fprintf(sum, "%s %d %d\n", file, info.Size(), info.ModTime().UnixNano())
	}

	hash := hex.EncodeToString(sum.Sum(nil))

	prev, err := s.hashProvider.GetGlobalHash(ctx)
	switch {
	case errors.Is(err, ErrHashNotFound):
	case err != nil:
		return false, "", fmt.Errorf("hash check failed: %w", err)
	case prev.Hash == hash:
		return false, hash, nil
	}

	if err := s.hashProvider.UpsertGlobalHash(ctx, HashRecord{ID: "steam_scanner_hash", Hash: hash}); err != nil {
		return false, "", fmt.Errorf("hash update failed: %w", err)
	}

	return true, hash, nil
}

// Scan returns the installed games of the libraries; tools and runtimes are left out.
func (s *steamScanner) Scan(ctx context.Context) ([]*Game, error) {
	log := s.log.With(slog.String("op", "steamScanner.Scan"))

	var games []*Game

	seen := map[uint32]bool{}

	for _, file := range s.manifests(ctx) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		game, err := readManifest(file)
		if err != nil {
			log.WarnContext(ctx, "an app manifest is left out", slog.String("file", file), slog.Any("error", err))
			continue
		}

		if game == nil || seen[game.SteamAppID] {
			continue
		}

		seen[game.SteamAppID] = true
		games = append(games, game)
	}

	return games, nil
}

// readManifest returns the game of an app manifest, or nil for an app that is not an
// installed game.
func readManifest(file string) (*Game, error) {
	app, err := readAppState(file)
	if err != nil {
		return nil, err
	}

	appID, err := strconv.ParseUint(app.str("appid"), 10, 32)
	if err != nil || appID == 0 {
		return nil, fmt.Errorf("bad appid %q", app.str("appid"))
	}

	name, installDir := strings.TrimSpace(app.str("name")), app.str("installdir")

	flags, _ := strconv.ParseUint(app.str("StateFlags"), 10, 64)
	if flags&steamStateFullyInstalled == 0 || name == "" || isSteamTool(uint32(appID), name) {
		return nil, nil
	}

	if !safeInstallDir(installDir) {
		return nil, fmt.Errorf("bad installdir %q", installDir)
	}

	library := filepath.Dir(filepath.Dir(file))

	path := filepath.Join(library, "steamapps", "common", installDir)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return nil, nil //nolint:nilerr // a game without its install directory is not installed
	}

	return &Game{
		Name:       name,
		Folder:     installDir,
		Path:       path,
		Platform:   SteamPlatform,
		SteamAppID: uint32(appID),
		Library:    library,
	}, nil
}

// readAppState returns the AppState block of an app manifest.
func readAppState(file string) (*vdf, error) {
	data, err := readSmall(file, maxManifestBytes)
	if err != nil {
		return nil, err
	}

	root, err := parseVDF(data)
	if err != nil {
		return nil, err
	}

	app := root.child("AppState")
	if app == nil {
		return nil, errors.New("no AppState")
	}

	return app, nil
}

// safeInstallDir tells whether the install directory stays inside the library's common
// directory: the name comes from a file anyone with the library can write.
func safeInstallDir(installDir string) bool {
	return installDir != "" && installDir != "." && installDir != ".." && !strings.ContainsAny(installDir, `/\`)
}

func isSteamTool(appID uint32, name string) bool {
	if steamTools[appID] {
		return true
	}

	lower := strings.ToLower(name)
	for _, prefix := range steamToolPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	return false
}

func readSmall(path string, limit int64) (string, error) {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}

	if int64(len(data)) > limit {
		return "", fmt.Errorf("%s is larger than %d bytes", path, limit)
	}

	return string(data), nil
}
