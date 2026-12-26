package play

import (
	"context"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
)

// SteamLibraries tells which Steam games a player owns.
type SteamLibraries interface {
	Owned(ctx context.Context, userID int64, steamID uint64, refresh bool) (steam.Library, error)
}

// WithSteamLibraries makes the steam mode check the games a player owns.
func (s *Service) WithSteamLibraries(libraries SteamLibraries) *Service {
	s.steamLibraries = libraries
	return s
}

// SteamGamePlaytime is what Steam reports for one owned catalog game.
type SteamGamePlaytime struct {
	Played       time.Duration
	LastPlayedAt time.Time
}

// SteamLibraryDTO is the player's Steam games as the catalog shows them.
type SteamLibraryDTO struct {
	Linked       bool
	Visible      bool
	OwnedGameIDs []string
	Playtime     map[string]SteamGamePlaytime
	RefreshedAt  time.Time
	Unavailable  bool
}

// PlayerSteamLibrary returns which of the library's games the player owns.
func (s *Service) PlayerSteamLibrary(ctx context.Context, player Player, refresh bool) (SteamLibraryDTO, error) {
	out := SteamLibraryDTO{Linked: player.SteamID != 0}
	if !out.Linked || s.steamLibraries == nil {
		return out, nil
	}

	lib, err := s.steamLibraries.Owned(ctx, player.UserID, player.SteamID, refresh)
	if err != nil {
		s.log.WarnContext(ctx, "Steam did not tell the player's games", slog.Int64("user_id", player.UserID), slog.Any("error", err))

		out.Unavailable = true

		return out, nil
	}

	out.Visible, out.RefreshedAt = lib.Visible, lib.FetchedAt

	games, err := s.library.GamesLibrary(ctx)
	if err != nil {
		return SteamLibraryDTO{}, err
	}

	for i := range games {
		game := &games[i]
		if game.SteamAppID == 0 || !lib.Owns(game.SteamAppID) {
			continue
		}

		out.OwnedGameIDs = append(out.OwnedGameIDs, game.ID)

		entry, ok := playtime(lib.Activity[game.SteamAppID])
		if !ok {
			continue
		}

		if out.Playtime == nil {
			out.Playtime = make(map[string]SteamGamePlaytime)
		}

		out.Playtime[game.ID] = entry
	}

	return out, nil
}

// playtime is what the player sees of Steam's activity for one game; false when Steam reported none.
func playtime(act steam.GameActivity) (SteamGamePlaytime, bool) {
	if act.PlayedMinutes == 0 && act.LastPlayedAt <= 0 {
		return SteamGamePlaytime{}, false
	}

	entry := SteamGamePlaytime{Played: time.Duration(act.PlayedMinutes) * time.Minute}
	if act.LastPlayedAt > 0 {
		entry.LastPlayedAt = time.Unix(act.LastPlayedAt, 0).UTC()
	}

	return entry, true
}

func (s *Service) checkSteamOwnership(ctx context.Context, player Player, appID uint32) error {
	if s.mode != ModeSteam {
		return nil
	}

	if player.SteamID == 0 {
		return ErrSteamNotLinked
	}

	if s.steamLibraries == nil {
		return nil
	}

	lib, err := s.steamLibraries.Owned(ctx, player.UserID, player.SteamID, false)
	if err != nil {
		s.log.WarnContext(ctx, "Steam did not tell the player's games, the Steam client will check", slog.Any("error", err))
		return nil
	}

	if !lib.Visible {
		return ErrSteamLibraryHidden
	}

	if !lib.Owns(appID) {
		if lib, err = s.steamLibraries.Owned(ctx, player.UserID, player.SteamID, true); err == nil && lib.Owns(appID) {
			return nil
		}

		return ErrGameNotOwned
	}

	return nil
}
