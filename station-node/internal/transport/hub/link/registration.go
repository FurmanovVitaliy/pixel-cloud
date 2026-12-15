package link

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbStation "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/station"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

// RegisterStation registers the station with the hub and returns station name.
func (c *Interlink) RegisterStation(ctx context.Context, location Location) (string, error) {
	log := c.log.With(slog.String("op", "GrpcHubClient.RegisterStation"))

	registerMsg := &pb.RegisterRequest{
		GeoData: &pbStation.GeoData{
			Country:   location.Country,
			Region:    location.Region,
			City:      location.City,
			Latitude:  location.Lat,
			Longitude: location.Lon,
			Timezone:  location.Timezone,
		},
	}

	if c.health != nil {
		h := c.health()
		registerMsg.Health = &pb.StationHealth{Versions: h.Versions, Problems: h.Problems}
	}

	hubClient := pb.NewStationNodeHubClient(c.client)

	var resp *pb.RegisterResponse

	err := doWithRetry(ctx, func() error {
		var registerErr error

		resp, registerErr = hubClient.RegisterStation(ctx, registerMsg)
		if registerErr != nil {
			// Check if error is retryable
			if c.isRetryableError(registerErr) {
				log.WarnContext(ctx, "station registration attempt failed (will retry)", slog.Any("error", registerErr))
				return registerErr
			}

			log.ErrorContext(ctx, "station registration failed permanently", slog.Any("error", registerErr))

			return permanent(apperror.Wrap(registerErr, ErrStationRegistrationFailed))
		}

		if !resp.Success {
			log.WarnContext(ctx, "station registration rejected by hub")
			return ErrHubRejectedConnection
		}

		return nil
	}, c.config.MaxRetries, c.config.RetryInterval)
	if err != nil {
		return "", apperror.Wrap(err, ErrStationRegistrationFailed)
	}

	m := fromProtoMode(resp.GetMode())
	log.InfoContext(ctx, "station registered successfully", slog.String("station_name", resp.StationName), slog.String("mode", string(m)))
	c.mu.Lock()
	c.stationName, c.location = resp.StationName, location
	c.mu.Unlock()

	if c.onMode != nil {
		c.onMode(ctx, m)
	}

	return resp.StationName, nil
}

// fromProtoMode is the mode the hub runs in; a hub before the modes sends none: circle.
func fromProtoMode(m pb.Mode) mode.Mode {
	if m == pb.Mode_MODE_STEAM {
		return mode.Steam
	}

	return mode.Circle
}

// registerAgain registers the station once more with its last location, for a hub that
// no longer knows its name: a restarted hub keeps stations only in its memory.
func (c *Interlink) registerAgain(ctx context.Context) error {
	c.mu.Lock()
	location := c.location
	c.mu.Unlock()
	_, err := c.RegisterStation(ctx, location)

	return err
}
