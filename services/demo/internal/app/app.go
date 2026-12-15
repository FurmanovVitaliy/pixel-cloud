package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcapp"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/transport/station"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/transport/web"
)

// sweepEvery is how often the session's limits are checked.
const sweepEvery = time.Second

// stationCallTimeout bounds the station's unary calls: its registration and its reports.
const stationCallTimeout = 30 * time.Second

// Signaling keepalive: the gateway's for GET /play.
var keepAlive = web.KeepAlive{PongWait: 15 * time.Second, PingPeriod: 10 * time.Second, WriteWait: 10 * time.Second}

// App is the showcase assembled from its configuration.
type App struct {
	log      *slog.Logger
	cfg      *config.Config
	showcase *showcase.Service
	station  *grpcapp.ServerGRPC
	web      *http.Server
}

// New assembles the showcase; it starts nothing yet.
func New(log *slog.Logger, cfg *config.Config) *App {
	cards := make([]showcase.Card, 0, len(cfg.Games))
	for i := range cfg.Games {
		g := cfg.Games[i]
		cards = append(cards, showcase.Card{
			Match: g.Match, Name: g.Name, URL: g.URL, Poster: g.Poster, Screenshots: g.Screenshots,
			Rating: g.Rating, Summary: g.Summary, Genres: g.Genres, ReleaseDate: g.ReleaseDate,
			AgeRating: g.AgeRating, Publisher: g.Publisher, Developer: g.Developer,
		})
	}

	sc := showcase.New(log, showcase.Limits{
		SessionDuration:   cfg.Limits.SessionDuration,
		DisconnectTimeout: cfg.Limits.DisconnectTimeout,
		PlaysPerMinute:    cfg.Limits.PlaysPerMinute,
	}, cards)

	st := station.New(log, sc)
	sc.OnEnded(st.Close)

	api := web.New(log, sc, st, web.Options{
		Origin:            cfg.SiteOrigin,
		BehindProxy:       cfg.BehindProxy,
		StunURLs:          cfg.StunURLs,
		KeepAlive:         keepAlive,
		MessagesPerSecond: cfg.Limits.SignalingMessagesPerSecond,
		MessageBurst:      cfg.Limits.SignalingMessageBurst,
	})

	return &App{
		log:      log,
		cfg:      cfg,
		showcase: sc,
		station: grpcapp.New(log, cfg.Station.Port, cfg.Station.TLSEnabled, stationCallTimeout, cfg.Station.Cert, cfg.Station.Key, st).
			ListenOn(cfg.Station.Host),
		web: &http.Server{
			Addr:              net.JoinHostPort(cfg.HTTP.Host, strconv.Itoa(cfg.HTTP.Port)),
			Handler:           api.Routes(),
			ReadHeaderTimeout: cfg.HTTP.ReadTimeout,
			ReadTimeout:       cfg.HTTP.ReadTimeout,
			IdleTimeout:       cfg.HTTP.IdleTimeout,
			// The signaling WebSocket outlives any write timeout: it sets its own deadlines.
		},
	}
}

// Run serves the station and the visitors until ctx is done or one of the servers fails.
func (a *App) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg   sync.WaitGroup
		errs = make([]error, 3)
	)

	wg.Go(func() {
		defer cancel()

		errs[0] = a.station.Run(ctx)
	})

	wg.Go(func() {
		defer cancel()

		errs[1] = a.serveWeb(ctx)
	})

	wg.Go(func() { a.showcase.Run(ctx, sweepEvery) })

	wg.Wait()

	return errors.Join(errs...)
}

func (a *App) serveWeb(ctx context.Context) error {
	var lc net.ListenConfig

	l, err := lc.Listen(ctx, "tcp", a.web.Addr)
	if err != nil {
		return fmt.Errorf("web: listen: %w", err)
	}

	a.log.InfoContext(ctx, "the visitors' API is running", slog.String("addr", l.Addr().String()))

	errCh := make(chan error, 1)

	go func() { errCh <- a.web.Serve(l) }()

	select {
	case serveErr := <-errCh: //coverage:ignore Serve on a listener that is open returns only on Shutdown
		return fmt.Errorf("web: serve: %w", serveErr)
	case <-ctx.Done():
	}

	stopCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.HTTP.ShutdownTimeout)
	defer stop()

	// Hijacked WebSockets are not the server's to close: their requests' contexts end with it.
	err = a.web.Shutdown(stopCtx)

	<-errCh //nolint:errcheck // http.ErrServerClosed, after Shutdown

	if err != nil && !errors.Is(err, context.DeadlineExceeded) { //coverage:ignore Shutdown fails only by its deadline
		return fmt.Errorf("web: shutdown: %w", err)
	}

	return nil
}
