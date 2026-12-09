package library

import (
	"context"
	"errors"
	"log/slog"
)

// GameCatalog finds a game by the names a station gives it — its file's and its folder's —
// and describes it under its canonical name (IGDB). found is false when the catalog
// has no game the names mean.
type GameCatalog interface {
	Describe(ctx context.Context, names ...string) (game Game, found bool, err error)
}

// SteamCatalog describes a Steam game by its app id after the Steam store. found is
// false when the store has no game of that id: a tool, a soundtrack, a removed app.
type SteamCatalog interface {
	DescribeApp(ctx context.Context, appID uint32) (game Game, found bool, err error)
}

// ReportedGame is a game as a station reports it.
type ReportedGame struct {
	// ID is the station's own id of the game.
	ID   string
	Name string
	// Folder is the name of the game's folder on the station, which reports it beside Name.
	Folder      string
	URL         string
	Poster      string
	Platform    string
	Rating      float32
	Summary     string
	Trailers    []string
	Screenshots []string
	Genres      []string
	ReleaseDate int32
	AgeRating   string
	Publisher   string
	Developer   string
	// SteamAppID is the game's Steam app id in the steam mode.
	SteamAppID uint32
}

// Resolved is what a station's report of its games came to.
type Resolved struct {
	// Games are the library's games the station has.
	Games []StationGame
	// Partial: a game of the report failed, so Games may leave out one the station has.
	Partial bool
	// Postponed are the games left for the station's next reports: the report used up its
	// catalog lookups.
	Postponed int
}

// A station's library report is bounded: a station, its owner or whoever took it
// over, must not flood the library or spend the hub's IGDB quota.
const (
	// maxReportedGames is the most games of one report the hub takes.
	maxReportedGames = 2000
	// maxGameNameLength is the longest name of a game the hub takes, in bytes.
	maxGameNameLength = 200
	// maxCatalogLookups is the most names one report makes the hub look up in the catalog; the
	// games beyond it join the library with the station's next reports.
	maxCatalogLookups = 50
)

// errLookupBudget: the report has used up its catalog lookups.
var errLookupBudget = errors.New("the report's catalog lookups are used up")

// WithCatalog makes the library name and describe new games after the catalog.
func (s *Service) WithCatalog(catalog GameCatalog) *Service {
	s.catalog = catalog
	return s
}

// WithSteamCatalog makes the library describe Steam games after the Steam store.
func (s *Service) WithSteamCatalog(catalog SteamCatalog) *Service {
	s.steamCatalog = catalog
	return s
}

// SteamMode makes the library's games those of the stations' Steam libraries: one game by
// its Steam app id.
func (s *Service) SteamMode(steam bool) *Service {
	s.steam = steam
	return s
}

// Resolve puts a station's reported games in the library, adding the cards it has none of, and
// tells which library games the station has. The station is not linked to them yet:
// SetStationGames does that.
func (s *Service) Resolve(ctx context.Context, stationID string, games []ReportedGame) (Resolved, error) {
	log := s.log.With(slog.String("op", "library.Resolve"), slog.String("station_id", stationID))

	if len(games) > maxReportedGames {
		log.WarnContext(ctx, "the station reports more games than the hub takes", slog.Int("reported", len(games)))
		games = games[:maxReportedGames]
	}

	res := Resolved{Games: make([]StationGame, 0, len(games))}
	lookups := maxCatalogLookups

	for i := range games {
		game := &games[i]

		if err := ctx.Err(); err != nil {
			return Resolved{}, err
		}

		if game.Name == "" || len(game.Name) > maxGameNameLength {
			log.WarnContext(ctx, "a game name is empty or too long, the game is left out", slog.String("source_id", game.ID))
			continue
		}

		libraryGame := s.libraryGame
		if s.steam {
			libraryGame = s.librarySteamGame
		}

		gameID, err := libraryGame(ctx, stationID, *game, &lookups)
		if errors.Is(err, errNotSteamGame) {
			log.WarnContext(ctx, "a game without a Steam app id in the steam mode, the game is left out", slog.String("source_id", game.ID))
			continue
		}

		if errors.Is(err, errLookupBudget) {
			res.Postponed++
			continue
		}

		if err != nil {
			// The game is named by the station's id for it, not its title.
			log.ErrorContext(ctx, "failed to put the station's game in the library",
				slog.Any("error", err),
				slog.String("source_id", game.ID))

			res.Partial = true

			continue
		}

		res.Games = append(res.Games, StationGame{GameID: gameID, SourceID: game.ID})
	}

	return res, nil
}

// libraryGame returns the library game a station's game is, adding its card if the library
// has none. Games are one game when their catalog names match: the
// station's name resolved by the catalog once, then from the remembered name.
// lookups is what is left of the report's catalog lookups; a game that needs one when none is
// left is errLookupBudget.
func (s *Service) libraryGame(ctx context.Context, stationID string, game ReportedGame, lookups *int) (string, error) {
	log := s.log.With(slog.String("station_id", stationID), slog.String("source_id", game.ID))

	name := game.Name

	catalogName, resolved, err := s.CatalogName(ctx, game.Name)
	if err != nil {
		return "", err
	}

	if resolved {
		name = catalogName
	}

	if gameID, ok, err := s.ExistsGame(ctx, name); err != nil || ok {
		return gameID, err
	}

	// Not in the library under that name. A station of an older version sends the game
	// already described; its description is used when the catalog cannot tell.
	gameLibrary := Game{
		Name:        game.Name,
		URL:         game.URL,
		Poster:      game.Poster,
		Rating:      game.Rating,
		Summary:     game.Summary,
		Trailers:    game.Trailers,
		Screenshots: game.Screenshots,
		Genres:      game.Genres,
		ReleaseDate: game.ReleaseDate,
		AgeRating:   game.AgeRating,
		Publisher:   game.Publisher,
		Developer:   game.Developer,
	}

	if s.catalog != nil {
		described, found, err := s.describeGame(ctx, log, game, lookups)
		if err != nil {
			return "", err
		}

		if found {
			if gameID, ok, err := s.ExistsGame(ctx, described.Name); err != nil || ok {
				return gameID, err
			}

			gameLibrary = described
		}
	}

	gameLibrary.ID = NamedGameID(gameLibrary.Name)

	gameLibrary.Platform = game.Platform
	if err := s.AddGame(ctx, gameLibrary); err != nil {
		return "", err
	}

	log.InfoContext(ctx, "new game added to library",
		slog.String("game_id", gameLibrary.ID))

	return gameLibrary.ID, nil
}

// errNotSteamGame: a station's game in the steam mode has no Steam app id.
var errNotSteamGame = errors.New("the game has no Steam app id")

// librarySteamGame is libraryGame of the steam mode: games are one game by their Steam app id,
// and the Steam store describes them. A store that cannot tell keeps the station's
// name; a store that has no such game keeps it as well, for the station's Steam has it.
func (s *Service) librarySteamGame(ctx context.Context, stationID string, game ReportedGame, lookups *int) (string, error) {
	log := s.log.With(slog.String("station_id", stationID), slog.String("source_id", game.ID))
	if game.SteamAppID == 0 {
		return "", errNotSteamGame
	}

	gameID, exists, err := s.ExistsSteamGame(ctx, game.SteamAppID)
	if err != nil {
		return "", err
	}

	if exists {
		return gameID, nil
	}

	gameLibrary := Game{Name: game.Name}

	if s.steamCatalog != nil {
		if *lookups <= 0 {
			return "", errLookupBudget
		}

		*lookups--

		described, found, err := s.steamCatalog.DescribeApp(ctx, game.SteamAppID)
		switch {
		case err != nil:
			log.WarnContext(ctx, "the Steam store is unavailable, the station's name is kept", slog.Any("error", err))
		case !found:
			log.InfoContext(ctx, "the Steam store has no such game, the station's name is kept")
		default:
			gameLibrary = described
		}
	}

	gameLibrary.ID = SteamGameID(game.SteamAppID)
	gameLibrary.Platform = game.Platform

	gameLibrary.SteamAppID = game.SteamAppID
	if err := s.AddGame(ctx, gameLibrary); err != nil {
		return "", err
	}

	log.InfoContext(ctx, "new Steam game added to library", slog.String("game_id", gameLibrary.ID))

	return gameLibrary.ID, nil
}

// describeGame asks the catalog about the game, spending one of lookups, and remembers the
// catalog's name of a game it knows. A catalog that cannot tell is not an error: the
// station's name is kept.
func (s *Service) describeGame(ctx context.Context, log *slog.Logger, game ReportedGame, lookups *int) (Game, bool, error) {
	if *lookups <= 0 {
		return Game{}, false, errLookupBudget
	}

	*lookups--
	names := []string{game.Name}
	// The folder only helps the search; a bad one is dropped, not the game.
	if game.Folder != "" && game.Folder != game.Name && len(game.Folder) <= maxGameNameLength {
		names = append(names, game.Folder)
	}

	described, found, err := s.catalog.Describe(ctx, names...)
	switch {
	case err != nil:
		log.WarnContext(ctx, "the game catalog is unavailable, the station's name is kept", slog.Any("error", err))
		return Game{}, false, nil
	case !found:
		log.InfoContext(ctx, "the game catalog has no such game, the station's name is kept")
		return Game{}, false, nil
	}

	if err := s.RememberCatalogName(ctx, game.Name, described.Name); err != nil {
		log.WarnContext(ctx, "failed to remember the catalog name", slog.Any("error", err))
	}

	return described, true, nil
}
