package play

import (
	"context"
	"sort"
)

// AdminStations returns the stations registered with this hub process.
func (s *Service) AdminStations(ctx context.Context) ([]AdminStationDTO, error) {
	var list []AdminStationDTO

	connected := s.commands.Stations()
	for i := range connected {
		live := &connected[i]

		dto := AdminStationDTO{
			Name:           live.ID,
			Address:        live.Address,
			ConnectedSince: live.ConnectedAt,
			Connected:      live.Connected,
			Health:         live.Health,
		}
		if kept, err := s.metadata.Station(ctx, live.ID); err == nil {
			dto.Load, dto.Available = kept.Load, kept.Available
		}

		dto.Games = s.library.StationGameCount(ctx, live.ID)
		list = append(list, dto)
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })

	return list, nil
}

// AdminPlaySessions returns all active play sessions, oldest first.
func (s *Service) AdminPlaySessions(ctx context.Context) []AdminPlaySessionDTO {
	sessions, err := s.sessions.ListSessions(ctx)
	if err != nil {
		return nil
	}

	out := make([]AdminPlaySessionDTO, 0, len(sessions))
	for _, sess := range sessions {
		dto := AdminPlaySessionDTO{
			ID:              sess.SessionID,
			PlayerID:        sess.OwnerID,
			GameID:          sess.GameID,
			Station:         sess.StationName,
			PlayerConnected: sess.Attached,
			Started:         sess.CreatedAt,
		}
		if game, err := s.library.Game(ctx, sess.GameID); err == nil {
			dto.GameName = game.Name
		}

		out = append(out, dto)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })

	return out
}

// AdminStopPlaySession stops a play session as a blocked player's is.
func (s *Service) AdminStopPlaySession(ctx context.Context, sessionID string) error {
	sess, err := s.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return ErrPlaySessionNotFound
	}

	s.stopPlaySession(ctx, sess.StationName, sessionID)

	return nil
}
