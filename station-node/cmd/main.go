package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/telemetry"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/app"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/install"
	"golang.org/x/sync/errgroup"
)

// commands set the station up from one file; without one the station runs. The
// owner's and the VPS's commands are pixel-cloud-owner's.
var commands = map[string]func(*install.Host, []string) error{
	"install":     install.Install,
	"update":      install.Update,
	"self-update": install.SelfUpdate,
	"uninstall":   install.Uninstall,
	"status":      install.Status,
	"session-net": install.SessionNet,
}

func main() {
	if len(os.Args) > 1 {
		if command, ok := commands[os.Args[1]]; ok {
			runCommand(command, os.Args[2:])
			return
		}
	}

	os.Exit(run())
}

// run runs the station until a signal stops it; its result is the exit code: 2 for a config
// the station cannot run with, 1 for resources it could not release.
func run() int {
	path := flag.String("config", os.Getenv("CONFIG_PATH"), "path to the config file (or CONFIG_PATH)")

	flag.Parse()

	cfg, retiredKeys, err := config.Load(*path)
	if err != nil {
		slog.Error("station: bad configuration", slog.Any("error", err))
		return 2
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	log := initLogger(cfg)
	log.Info("starting station-node")

	if len(retiredKeys) > 0 {
		log.Warn("the config names settings the station no longer has; they are passed over", slog.Any("keys", retiredKeys))
	}

	// Traces and metrics, exported only when the operator sets OTEL_EXPORTER_OTLP_ENDPOINT. A
	// collector set up wrong costs the export, not the service.
	if shutdownTelemetry, telErr := telemetry.Setup(ctx, "station-node", telemetry.BuildVersion()); telErr != nil {
		log.Error("failed to set up telemetry, running without it", slog.Any("error", telErr))
	} else {
		defer func() { _ = shutdownTelemetry.Within(5 * time.Second) }()
	}

	log.Info("configuration loaded", "config", cfg.LogValue())

	application, err := app.New(log, cfg)
	if err != nil {
		log.Error("failed to assemble the station", slog.Any("error", err))
		return 1
	}

	// Run all services
	if err := runServices(ctx, log, cancel, application.Services); err != nil {
		log.Error("service exited with error", "error", err)
	}

	stopServices(application.Services, log)

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), closeTimeout)
	defer shutdownCancel()

	if closeErr := application.Close(shutdownCtx); closeErr != nil {
		log.Error("station stopped with resources it could not release", "error", closeErr)
		return 1
	}

	log.Info("station stopped")

	return 0
}

// closeTimeout bounds giving back what the sessions held once they stopped.
const closeTimeout = 30 * time.Second

// runCommand executes a one-shot station command and exits on failure.
func runCommand(command func(*install.Host, []string) error, args []string) {
	dryRun := os.Getenv("PIXEL_CLOUD_DRY_RUN_ROOT")

	host := install.NewHost("/", false)
	if dryRun != "" {
		host = install.NewHost(dryRun, true)
	}

	if err := command(host, args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// initLogger writes the log as JSON, or as text for a person reading a local run.
func initLogger(cfg *config.Config) *slog.Logger {
	var level slog.Level

	_ = level.UnmarshalText([]byte(cfg.Logger.Level)) // the config allows only known levels

	opts := &slog.HandlerOptions{Level: level, AddSource: cfg.Logger.Source}
	if cfg.Logger.JSON {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}

	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

func runServices(ctx context.Context, log *slog.Logger, cancel context.CancelFunc, services []app.Service) error {
	g, ctx := errgroup.WithContext(ctx)

	for _, svc := range services {
		s := svc

		g.Go(func() error {
			defer func() {
				if r := recover(); r != nil {
					log.ErrorContext(ctx, "panic in service", slog.Any("panic", r))
					cancel()
				}
			}()

			if err := s.Start(ctx); err != nil {
				return fmt.Errorf("service run error: %w", err)
			}

			return nil
		})
	}

	// shutdown listener
	g.Go(func() error {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

		select {
		case sig := <-stop:
			log.InfoContext(ctx, "shutdown signal received", slog.String("signal", sig.String()))
			cancel()
		case <-ctx.Done():
		}

		return nil
	})

	return g.Wait()
}

// stopServices stops the services in the reverse of their start: the station stops taking the
// hub's commands first, the sessions end next. A failure is logged and the others still stop.
func stopServices(services []app.Service, log *slog.Logger) {
	for _, svc := range slices.Backward(services) {
		log.Info("stopping service", slog.String("type", fmt.Sprintf("%T", svc)))

		if err := svc.Stop(); err != nil {
			log.Error("a service failed to stop", slog.String("type", fmt.Sprintf("%T", svc)), slog.Any("error", err))
		}
	}
}
