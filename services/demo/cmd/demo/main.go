package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/app"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/config"
)

func main() {
	os.Exit(run())
}

func run() int {
	path := flag.String("config", os.Getenv("CONFIG_PATH"), "path to the config file (or CONFIG_PATH)")

	flag.Parse()

	cfg, err := config.Load(*path)
	if err != nil {
		slog.Error("demo: bad configuration", slog.Any("error", err))
		return 2
	}

	log := newLogger(os.Stdout, cfg.Logger)
	log.Info("starting the guest showcase", slog.Any("config", cfg))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.New(log, cfg).Run(ctx); err != nil {
		log.Error("the guest showcase stopped with an error", slog.Any("error", err))
		return 1
	}

	log.Info("the guest showcase stopped")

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
