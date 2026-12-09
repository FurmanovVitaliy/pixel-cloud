package hub

import (
	"context"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
)

// The station reports its load at loadEvery, so the hub picks stations by it, and scans and
// reports its library at libraryEvery; both once at the start.
const (
	loadEvery    = 30 * time.Second
	libraryEvery = time.Hour
)

// runEvery runs report at once and then every interval, under wg, until ctx is done. A run that
// outlasts the interval makes the ticker drop ticks instead of starting a second run beside it,
// and Stop waits for the last run, so none sends after the station closes its channels.
func (s *Station) runEvery(ctx context.Context, interval time.Duration, report func(context.Context)) {
	defer s.wg.Done()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	report(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			report(ctx)
		}
	}
}

// reportLoad sends the hub the station's average load, with its free player slots.
func (s *Station) reportLoad(ctx context.Context) {
	s.send(ctx, &link.Task{
		Type:    link.TaskTypeStationLoad,
		Payload: &link.StationLoadPayload{Load: s.services.MonitoringService.GetAverageLoad()},
	})
}

// scanLibrary scans the library again and reports it.
func (s *Station) scanLibrary(ctx context.Context) {
	if err := s.services.ScannerService.ForceRescan(ctx); err != nil {
		s.log.WarnContext(ctx, "failed to scan the library", slog.Any("error", err))
		return
	}

	s.ReportLibrary(ctx)
}

// ReportLibrary sends the library the station already has, without scanning again. The hub
// drops the games of a station whose stream broke, and the next scan may be an hour away.
func (s *Station) ReportLibrary(ctx context.Context) {
	games, hash, err := s.services.ScannerService.GetGames(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "failed to read the library", slog.Any("error", err))
		return
	}

	s.send(ctx, &link.Task{
		Type:    link.TaskTypeGamesWithHash,
		Payload: &link.GamesWithHashPayload{Games: games, Hash: hash},
	})
}

// send queues a report for the hub; a stopping station drops it.
func (s *Station) send(ctx context.Context, task *link.Task) {
	select {
	case s.taskSendCh <- task:
	case <-ctx.Done():
	}
}
