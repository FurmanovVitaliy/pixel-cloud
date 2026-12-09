package library

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

// Errors returned by the library service.
var (
	ErrFailedToGetGames  = apperror.New("library-service", "LS-001", "failed to get games")
	ErrFailedToGetGame   = apperror.New("library-service", "LS-002", "failed to get game")
	ErrFailedToAddGame   = apperror.New("library-service", "LS-003", "failed to add game to library")
	ErrGameAlreadyExists = apperror.New("library-service", "LS-004", "game already exists")
)

type gameProvider interface {
	Game(ctx context.Context, id string) (Game, error)
	Games(ctx context.Context) ([]Game, error)
	AddGame(ctx context.Context, game Game) error
	ExistsGame(ctx context.Context, gameName string) (string, bool, error)
	CatalogName(ctx context.Context, stationName string) (string, bool, error)
	RememberCatalogName(ctx context.Context, stationName, catalogName string) error
	ExistsSteamGame(ctx context.Context, appID uint32) (string, bool, error)
	DropAll(ctx context.Context) (int, error)
}

// Service is the library: the games' cards in Redis and, via LinksStore,
// which connected stations have them. A game is in the library while a station has it.
type Service struct {
	log      *slog.Logger
	provider gameProvider
	links    LinksStore
	// catalog names and describes the games stations bring; nil keeps the stations' names.
	catalog GameCatalog
	// steamCatalog describes Steam games by app id in the steam mode; nil keeps the stations'
	// names.
	steamCatalog SteamCatalog
	// steam: the games are the stations' Steam games, one game by Steam app id.
	steam bool
}

// NewService creates a game library service.
func NewService(log *slog.Logger, provider gameProvider) *Service {
	return &Service{log: log, provider: provider, links: newLinks()}
}

// WithLinks sets the store for station-game links (e.g. Redis for multi-instance hub).
func (s *Service) WithLinks(store LinksStore) *Service {
	if store != nil {
		s.links = store
	}

	return s
}

// GamesLibrary returns the games some station has.
func (s *Service) GamesLibrary(ctx context.Context) ([]Game, error) {
	op := "library.Service.GamesLibrary"
	log := s.log.With(slog.String("op", op))

	cards, err := s.provider.Games(ctx)
	if err != nil {
		log.ErrorContext(ctx, "failed to get games", slog.Any("error", err))
		return nil, apperror.Wrap(err, ErrFailedToGetGames)
	}

	ids := make([]string, len(cards))
	for i := range cards {
		ids[i] = cards[i].ID
	}

	active, err := s.links.HasAny(ctx, ids)
	if err != nil {
		log.ErrorContext(ctx, "failed to check active games", slog.Any("error", err))
		return nil, apperror.Wrap(err, ErrFailedToGetGames)
	}

	games := make([]Game, 0, len(cards))
	for i := range cards {
		if active[cards[i].ID] {
			games = append(games, cards[i])
		}
	}

	return games, nil
}

// Game returns the game with the id; a game no station has is not found.
func (s *Service) Game(ctx context.Context, id string) (Game, error) {
	op := "library.Service.Game"
	log := s.log.With(slog.String("op", op), slog.String("id", id))

	has, err := s.links.Has(ctx, id)
	if err != nil {
		log.ErrorContext(ctx, "failed to check game links", slog.Any("error", err))
		return Game{}, apperror.Wrap(err, ErrFailedToGetGame)
	}

	if !has {
		return Game{}, apperror.Wrap(ErrGameNotFound, ErrFailedToGetGame)
	}

	game, err := s.provider.Game(ctx, id)
	if err != nil {
		log.ErrorContext(ctx, "failed to get game", slog.Any("error", err))
		return Game{}, apperror.Wrap(err, ErrFailedToGetGame)
	}

	return game, nil
}

// AddGame adds the game's card; it shows once a station that has it is linked to it.
func (s *Service) AddGame(ctx context.Context, game Game) error {
	op := "library.Service.AddGame"
	log := s.log.With(slog.String("op", op), slog.String("game_id", game.ID))

	if err := s.provider.AddGame(ctx, game); err != nil {
		log.ErrorContext(ctx, "failed to add game to library", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToAddGame)
	}

	return nil
}

// ExistsGame reports whether the library has a game with the name, and its id.
func (s *Service) ExistsGame(ctx context.Context, gameName string) (string, bool, error) {
	op := "library.Service.ExistsGame"
	log := s.log.With(slog.String("op", op))

	gameID, exists, err := s.provider.ExistsGame(ctx, gameName)
	if err != nil {
		log.ErrorContext(ctx, "failed to check game existence", slog.Any("error", err))
		return "", false, err
	}

	return gameID, exists, nil
}

// SetStationGames makes games the station's games, in one step. With
// keepUnreported the station keeps the games it had that are not among them: a report one of
// whose games failed may leave out a game the station has.
func (s *Service) SetStationGames(ctx context.Context, stationID string, games []StationGame, keepUnreported bool) error {
	return s.links.Set(ctx, stationID, games, keepUnreported)
}

// DropStation forgets the games of a station that left and returns how many it had.
func (s *Service) DropStation(ctx context.Context, stationID string) (int, error) {
	return s.links.Drop(ctx, stationID)
}

// GameStations are the stations that have the game.
func (s *Service) GameStations(ctx context.Context, gameID string) []string {
	stations, err := s.links.Stations(ctx, gameID)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to get game stations", slog.String("game_id", gameID), slog.Any("error", err))
		return nil
	}

	return stations
}

// SourceID is the station's own id of the game; false when the station does not have it.
func (s *Service) SourceID(ctx context.Context, stationID, gameID string) (string, bool) {
	src, ok, err := s.links.SourceID(ctx, stationID, gameID)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to get game source id", slog.String("station_id", stationID), slog.String("game_id", gameID), slog.Any("error", err))
		return "", false
	}

	return src, ok
}

// StationGameCount is how many of the library's games the station has.
func (s *Service) StationGameCount(ctx context.Context, stationID string) int {
	n, err := s.links.Count(ctx, stationID)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to count station games", slog.String("station_id", stationID), slog.Any("error", err))
		return 0
	}

	return n
}

// CatalogName returns the catalog name a station's name of a game was resolved to.
func (s *Service) CatalogName(ctx context.Context, stationName string) (string, bool, error) {
	return s.provider.CatalogName(ctx, stationName)
}

// RememberCatalogName records what a station's name of a game resolved to.
func (s *Service) RememberCatalogName(ctx context.Context, stationName, catalogName string) error {
	return s.provider.RememberCatalogName(ctx, stationName, catalogName)
}

// ExistsSteamGame returns the library id of the Steam game with this app id.
func (s *Service) ExistsSteamGame(ctx context.Context, appID uint32) (string, bool, error) {
	return s.provider.ExistsSteamGame(ctx, appID)
}

// DropAll deletes every card and returns how many: a starting hub has no station, and the
// games come back described by this version of the hub. The two modes' games never
// mix either. What station names resolved to stays.
func (s *Service) DropAll(ctx context.Context) (int, error) {
	return s.provider.DropAll(ctx)
}
