package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/telemetry"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/app"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/config"
)

// telemetryFlushTimeout bounds the export of the last traces and metrics at the stop.
const telemetryFlushTimeout = 5 * time.Second

func main() {
	os.Exit(run())
}

func run() int {
	path := flag.String("config", os.Getenv("CONFIG_PATH"), "path to the config file (or CONFIG_PATH)")

	flag.Parse()

	cfg, err := config.Load(*path)
	if err != nil {
		slog.Error("hub: bad configuration", slog.Any("error", err))
		return 2
	}

	log := newLogger(os.Stdout, cfg.Logger)
	// The packages that still find their logger in the context fall back to the default one.
	slog.SetDefault(log)
	log.Info("starting hub", slog.Any("config", cfg))

	if retired := cfg.Retired(); len(retired) > 0 {
		log.Warn("the config names retired keys; the hub passes them over", slog.Any("keys", retired))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Traces and metrics, exported only when the operator sets OTEL_EXPORTER_OTLP_ENDPOINT. A
	// collector set up wrong costs the export, not the service.
	if shutdownTelemetry, telErr := telemetry.Setup(ctx, cfg.App.Name, cfg.App.Version); telErr != nil {
		log.Error("failed to set up telemetry, running without it", slog.Any("error", telErr))
	} else {
		defer func() { _ = shutdownTelemetry.Within(telemetryFlushTimeout) }()
	}

	hub, err := app.New(ctx, log, cfg)
	if err != nil {
		log.Error("failed to assemble the hub", slog.Any("error", err))
		return 1
	}

	if err := hub.Run(ctx); err != nil {
		log.Error("hub stopped with an error", slog.Any("error", err))
		return 1
	}

	log.Info("hub stopped")

	return 0
}

// newLogger writes the log as JSON, or as text for a person reading a local run.
func newLogger(w io.Writer, cfg config.Logger) *slog.Logger {
	var level slog.Level

	_ = level.UnmarshalText([]byte(cfg.Level)) // the config allows only known levels

	opts := &slog.HandlerOptions{Level: level, AddSource: cfg.Source}
	if cfg.JSON {
		return slog.New(slog.NewJSONHandler(w, opts))
	}

	return slog.New(slog.NewTextHandler(w, opts))
}
