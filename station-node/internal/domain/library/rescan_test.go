package library

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestForceRescan_WaitsForARunningScan(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.scanInProgress.Store(true)

	go func() {
		time.Sleep(150 * time.Millisecond)
		s.scanInProgress.Store(false)
	}()

	start := time.Now()

	if err := s.ForceRescan(context.Background()); err != nil {
		t.Fatalf("ForceRescan during a running scan: %v", err)
	}

	if time.Since(start) < 100*time.Millisecond {
		t.Fatal("ForceRescan returned before the running scan finished")
	}
}

func TestForceRescan_GivesUpWithItsContext(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.scanInProgress.Store(true)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	if err := s.ForceRescan(ctx); err == nil {
		t.Fatal("ForceRescan waited past its context")
	}
}
