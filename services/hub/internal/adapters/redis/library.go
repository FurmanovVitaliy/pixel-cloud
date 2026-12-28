package redis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

// Errors returned by the library storage.
var (
	ErrInternal             = apperror.New("library-dao", "LD-000", "internal error")
	ErrNotFound             = library.ErrGameNotFound
	ErrFailedToGetGamesList = apperror.New("library-dao", "LD-002", "failed to get games list")
	ErrCheckGameExistence   = apperror.New("library-dao", "LD-003", "failed to check game existence")
	ErrFailedToAddGame      = apperror.New("library-dao", "LD-004", "failed to add game")
	ErrFailedToGetGame      = apperror.New("library-dao", "LD-005", "failed to get game")
)

// LibraryStorage keeps the game library in Redis.
type LibraryStorage struct {
	client redisClient.RedisClient
}

// NewLibraryStorage creates the library storage over the Redis client.
func NewLibraryStorage(client redisClient.RedisClient) *LibraryStorage {
	return &LibraryStorage{client: client}
}

// Games returns the library's games; a damaged record is left out.
func (s *LibraryStorage) Games(ctx context.Context) ([]library.Game, error) {
	// Get all game IDs
	gameMap, err := s.client.HGetAll(ctx, "games:all")
	if err != nil {
		return nil, apperror.Wrap(err, ErrFailedToGetGamesList)
	}

	if len(gameMap) == 0 {
		return []library.Game{}, nil
	}

	pipe := s.client.Pipeline()

	// Command maps that hold the results
	gameCmds := make(map[string]*redis.StringStringMapCmd)
	genresCmds := make(map[string]*redis.StringSliceCmd)
	trailersCmds := make(map[string]*redis.StringSliceCmd)
	screenshotsCmds := make(map[string]*redis.StringSliceCmd)

	for gameID := range gameMap {
		// Commands that fetch the data
		gameKey := fmt.Sprintf("games:%s:details", gameID)
		gameCmds[gameID] = pipe.HGetAll(ctx, gameKey)

		// Commands that fetch the related data
		genresCmds[gameID] = pipe.SMembers(ctx, fmt.Sprintf("games:%s:genres", gameID))
		trailersCmds[gameID] = pipe.SMembers(ctx, fmt.Sprintf("games:%s:trailers", gameID))
		screenshotsCmds[gameID] = pipe.SMembers(ctx, fmt.Sprintf("games:%s:screenshots", gameID))
	}

	// Run the pipeline
	if _, err := pipe.Exec(ctx); err != nil { //coverage:ignore Redis failing between two calls of one operation
		return nil, apperror.Wrap(err, ErrInternal)
	}

	var games []library.Game

	for gameID, gameName := range gameMap {
		gameData, err := gameCmds[gameID].Result()
		if err != nil || len(gameData) == 0 {
			continue // Skip damaged records
		}

		game := gameFromDetails(gameID, gameName, gameData, genresCmds[gameID], trailersCmds[gameID], screenshotsCmds[gameID])

		games = append(games, game)
	}

	return games, nil
}

// Game returns the game with the id.
func (s *LibraryStorage) Game(ctx context.Context, id string) (library.Game, error) {
	// Check whether the game is in the common list
	gameName, err := s.client.HGet(ctx, "games:all", id)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return library.Game{}, apperror.Wrap(err, ErrNotFound).WithFields(apperror.ErrorFields{
				"game_id":  id,
				"gameName": gameName,
			})
		}

		return library.Game{}, apperror.Wrap(err, ErrFailedToGetGame).WithFields(apperror.ErrorFields{
			"game_id":   id,
			"game_name": gameName,
		})
	}

	pipe := s.client.Pipeline()

	// Get the game's main data
	gameCmd := pipe.HGetAll(ctx, fmt.Sprintf("games:%s:details", id))
	genresCmd := pipe.SMembers(ctx, fmt.Sprintf("games:%s:genres", id))
	trailersCmd := pipe.SMembers(ctx, fmt.Sprintf("games:%s:trailers", id))
	screenshotsCmd := pipe.SMembers(ctx, fmt.Sprintf("games:%s:screenshots", id))

	// Run all commands in one pipeline
	if _, execErr := pipe.Exec(ctx); execErr != nil { //coverage:ignore Redis failing between two calls of one operation
		return library.Game{}, apperror.Wrap(execErr, ErrInternal)
	}

	// Extract the result
	// A record without its details is not found. Wrap of a nil error is nil, so it is said on its
	// own.
	gameData, err := gameCmd.Result()
	if err != nil || len(gameData) == 0 {
		return library.Game{}, ErrNotFound.AddFields(apperror.ErrorFields{"game_id": id})
	}

	game := gameFromDetails(id, gameName, gameData, genresCmd, trailersCmd, screenshotsCmd)

	return game, nil
}

// ExistsGame reports whether the library has a game with the name, and its id.
func (s *LibraryStorage) ExistsGame(ctx context.Context, gameName string) (string, bool, error) {
	sanitizedName := library.SanitizeName(gameName)
	gameNameKey := "games:name:" + sanitizedName

	gameID, err := s.client.Get(ctx, gameNameKey)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}

		return "", false, apperror.Wrap(err, ErrCheckGameExistence)
	}

	return gameID, true, nil
}

// AddGame adds the game's card to the library; a card the library has under its name stays.
func (s *LibraryStorage) AddGame(ctx context.Context, game library.Game) error {
	sanitizedName := library.SanitizeName(game.Name)
	// A Steam game is one game by its app id: two games may share a name.
	gameNameKey := "games:name:" + sanitizedName
	if game.SteamAppID != 0 {
		gameNameKey = steamKey(game.SteamAppID)
	}

	_, err := s.client.Get(ctx, gameNameKey)
	if err == nil {
		return nil
	}

	if !errors.Is(err, redis.Nil) {
		return apperror.Wrap(err, ErrCheckGameExistence)
	}

	pipe := s.client.TxPipeline()
	pipe.Set(ctx, gameNameKey, game.ID, 0)
	pipe.HSet(ctx, "games:all", game.ID, sanitizedName)
	pipe.HSet(ctx, fmt.Sprintf("games:%s:details", game.ID), map[string]any{
		"name":             game.Name,
		"url":              game.URL,
		"poster":           game.Poster,
		"platform":         game.Platform,
		"rating":           game.Rating,
		"summary":          game.Summary,
		"release_date":     game.ReleaseDate,
		"age_rating":       game.AgeRating,
		"publisher":        game.Publisher,
		"developer":        game.Developer,
		"steam_app_id":     game.SteamAppID,
		"main_seconds":     game.TimeToBeat.Main,
		"extras_seconds":   game.TimeToBeat.Extras,
		"complete_seconds": game.TimeToBeat.Complete,
		"logo":             game.Logo,
	})

	if len(game.Genres) > 0 {
		pipe.SAdd(ctx, fmt.Sprintf("games:%s:genres", game.ID), game.Genres)
	}

	if len(game.Trailers) > 0 {
		pipe.SAdd(ctx, fmt.Sprintf("games:%s:trailers", game.ID), game.Trailers)
	}

	if len(game.Screenshots) > 0 {
		pipe.SAdd(ctx, fmt.Sprintf("games:%s:screenshots", game.ID), game.Screenshots)
	}

	if _, err := pipe.Exec(ctx); err != nil { //coverage:ignore Redis failing between two calls of one operation
		return apperror.Wrap(err, ErrFailedToAddGame)
	}

	return nil
}

func (s *LibraryStorage) deleteGame(ctx context.Context, gameID string) error {
	// Get game name first to delete name key
	gameName, err := s.client.HGet(ctx, "games:all", gameID)
	if err != nil && !errors.Is(err, redis.Nil) { //coverage:ignore Redis failing between two calls of one operation
		return apperror.Wrap(err, ErrInternal)
	}

	appIDField, err := s.client.HGet(ctx, fmt.Sprintf("games:%s:details", gameID), "steam_app_id")
	if err != nil && !errors.Is(err, redis.Nil) { //coverage:ignore Redis failing between two calls of one operation
		return apperror.Wrap(err, ErrInternal)
	}

	pipe := s.client.TxPipeline()

	// Delete game name mapping
	if gameName != "" {
		sanitizedName := library.SanitizeName(gameName)
		gameNameKey := "games:name:" + sanitizedName
		pipe.Del(ctx, gameNameKey)
	}

	if appID := parseUint32(appIDField); appID != 0 {
		pipe.Del(ctx, steamKey(appID))
	}

	// Delete from games:all hash
	pipe.HDel(ctx, "games:all", gameID)

	// Delete all game data
	pipe.Del(ctx,
		fmt.Sprintf("games:%s:details", gameID),
		fmt.Sprintf("games:%s:genres", gameID),
		fmt.Sprintf("games:%s:trailers", gameID),
		fmt.Sprintf("games:%s:screenshots", gameID),
		// Kept by older hubs.
		fmt.Sprintf("games:%s:stations", gameID),
	)

	_, err = pipe.Exec(ctx)
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return apperror.Wrap(err, ErrFailedToAddGame)
	}

	return nil
}

// aliasKey is where the catalog name of a station's name of a game is kept: under a hash of
// that name, not the name itself, so Redis does not hold how the stations name their folders.
func aliasKey(stationName string) string {
	sum := sha256.Sum256([]byte(stationName))
	return "games:alias-sha256:" + hex.EncodeToString(sum[:])
}

// CatalogName returns the catalog name a station's name of a game was resolved to.
func (s *LibraryStorage) CatalogName(ctx context.Context, stationName string) (string, bool, error) {
	name, err := s.client.Get(ctx, aliasKey(stationName))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}

		return "", false, apperror.Wrap(err, ErrCheckGameExistence)
	}

	return name, true, nil
}

// RememberCatalogName records what a station's name of a game resolved to; it outlives the
// game in the library, so a station bringing the game back is not looked up again.
func (s *LibraryStorage) RememberCatalogName(ctx context.Context, stationName, catalogName string) error {
	if err := s.client.Set(ctx, aliasKey(stationName), catalogName, 0); err != nil {
		return apperror.Wrap(err, ErrFailedToAddGame)
	}

	return nil
}

// steamKey holds the library id of the Steam game with this app id.
func steamKey(appID uint32) string {
	return "games:steam:" + strconv.FormatUint(uint64(appID), 10)
}

func parseUint32(field string) uint32 {
	n, err := strconv.ParseUint(field, 10, 32)
	if err != nil {
		return 0
	}

	return uint32(n)
}

// ExistsSteamGame returns the library id of the Steam game with this app id, if the library
// has it.
func (s *LibraryStorage) ExistsSteamGame(ctx context.Context, appID uint32) (string, bool, error) {
	gameID, err := s.client.Get(ctx, steamKey(appID))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}

		return "", false, apperror.Wrap(err, ErrCheckGameExistence)
	}

	return gameID, true, nil
}

// DropAll deletes every game of the library and returns how many.
func (s *LibraryStorage) DropAll(ctx context.Context) (int, error) {
	games, err := s.client.HGetAll(ctx, "games:all")
	if err != nil && !errors.Is(err, redis.Nil) {
		return 0, apperror.Wrap(err, ErrInternal)
	}

	for id := range games {
		if err := s.deleteGame(ctx, id); err != nil { //coverage:ignore Redis failing between two calls of one operation
			return 0, err
		}
	}

	// The mode the library was built in, kept by older hubs.
	if err := s.client.Del(ctx, "games:mode"); err != nil { //coverage:ignore Redis failing between two calls of one operation
		return 0, apperror.Wrap(err, ErrInternal)
	}

	return len(games), nil
}

// gameFromDetails builds the game from its details hash and the results of its genres,
// trailers and screenshots. The name is the card's own; "games:all" keeps it with ":" replaced
// for the keys, and gives it only to a card of an older hub that has none.
func gameFromDetails(id, name string, gameData map[string]string, genresCmd, trailersCmd, screenshotsCmd *redis.StringSliceCmd) library.Game {
	game := library.Game{
		ID:        id,
		Name:      name,
		URL:       gameData["url"],
		Poster:    gameData["poster"],
		Platform:  gameData["platform"],
		Summary:   gameData["summary"],
		AgeRating: gameData["age_rating"],
		Publisher: gameData["publisher"],
		Developer: gameData["developer"],
		Logo:      gameData["logo"],
	}

	if own := gameData["name"]; own != "" {
		game.Name = own
	}

	if ratingStr := gameData["rating"]; ratingStr != "" {
		if rating, err := strconv.ParseFloat(ratingStr, 64); err == nil {
			game.Rating = float32(rating)
		}
	}

	if dateStr := gameData["release_date"]; dateStr != "" {
		if date, err := strconv.Atoi(dateStr); err == nil {
			//nolint:gosec // G109: a year fits int32
			game.ReleaseDate = int32(date)
		}
	}

	game.SteamAppID = parseUint32(gameData["steam_app_id"])
	game.TimeToBeat = library.TimeToBeat{
		Main:     parseUint32(gameData["main_seconds"]),
		Extras:   parseUint32(gameData["extras_seconds"]),
		Complete: parseUint32(gameData["complete_seconds"]),
	}

	if genres, err := genresCmd.Result(); err == nil {
		game.Genres = genres
	}

	if trailers, err := trailersCmd.Result(); err == nil {
		game.Trailers = trailers
	}

	if screenshots, err := screenshotsCmd.Result(); err == nil {
		game.Screenshots = screenshots
	}

	return game
}
