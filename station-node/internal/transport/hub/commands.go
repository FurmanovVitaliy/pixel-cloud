package hub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
)

// The error codes of a failed command, beside link.ErrorCodeSteamNotReady.
const (
	errorCodeUnknownCommand = "CMD-000"
	errorCodeFailed         = "WORKFLOW_ERROR"
)

// sendResponseWait bounds the wait for room to queue a command's answer to the hub.
const sendResponseWait = 5 * time.Second

// commandTimeouts bound each command; a command of another type gets defaultCommandTimeout.
func commandTimeouts() map[link.CommandType]time.Duration {
	return map[link.CommandType]time.Duration{
		link.CommandTypeRecalculateResources: 10 * time.Second,  // reads the metrics
		link.CommandTypeCreatePlaySession:    2 * time.Minute,   // restores the player's data from the hub first
		link.CommandTypeStartPlaySession:     120 * time.Second, // the container's start and WebRTC
		link.CommandTypePausePlaySession:     30 * time.Second,  // stops the stream only
		link.CommandTypeStopPlaySession:      30 * time.Second,
	}
}

const defaultCommandTimeout = 30 * time.Second

// runCommands runs the hub's commands one at a time, in the order they came, and queues each
// answer for the hub. It runs under wg until ctx is done or the commands stop.
func (s *Station) runCommands(ctx context.Context) {
	defer s.wg.Done()

	log := s.log.With(slog.String("op", "station.runCommands"))

	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-s.commandRecvCh:
			response := s.runCommand(ctx, cmd)

			wait := time.NewTimer(s.responseWait)
			select {
			case s.commandSendCh <- response:
			case <-ctx.Done():
				wait.Stop()
				return
			case <-wait.C:
				log.ErrorContext(ctx, "timeout sending response to channel", slog.String("command_id", cmd.ID))
			}

			wait.Stop()
		}
	}
}

// runCommand runs one command within its time and answers it: COMPLETED, FAILED with a code
// the hub tells apart, or TIMED_OUT when it finished only after its time.
func (s *Station) runCommand(ctx context.Context, cmd *link.Command) *link.CommandResponse {
	timeout, known := s.timeouts[cmd.CommandType]
	if !known {
		timeout = defaultCommandTimeout
	}

	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	payload, err := s.execute(cmdCtx, cmd)
	took := time.Since(start)

	switch {
	case errors.Is(err, errUnknownCommand):
		s.log.ErrorContext(ctx, "unknown command type received",
			slog.String("command_id", cmd.ID), slog.String("command_type", string(cmd.CommandType)))

		return &link.CommandResponse{
			ID: cmd.ID, Status: link.CommandStatusFailed,
			ErrorCode: errorCodeUnknownCommand, ErrorMessage: errUnknownCommand.Error(),
		}
	case err != nil:
		s.log.ErrorContext(ctx, "command failed",
			slog.String("command_id", cmd.ID), slog.String("command_type", string(cmd.CommandType)), slog.Any("error", err))

		return &link.CommandResponse{
			ID: cmd.ID, Status: link.CommandStatusFailed,
			ErrorCode: errorCode(err), ErrorMessage: err.Error(), ExecutionTime: took,
		}
	case errors.Is(cmdCtx.Err(), context.DeadlineExceeded):
		return &link.CommandResponse{ID: cmd.ID, Status: link.CommandStatusTimeout, ExecutionTime: took}
	}

	return &link.CommandResponse{
		ID: cmd.ID, Status: link.CommandStatusCompleted,
		ExecutionTime: took, CommandResponsePayload: payload,
	}
}

var errUnknownCommand = errors.New("command workflow not found")

// errorCode is the code of a failed command: a session refused while the Steam client downloads
// has its own, so the hub tells the player why.
func errorCode(err error) string {
	if errors.Is(err, sessions.ErrSteamNotReady) {
		return link.ErrorCodeSteamNotReady
	}

	return errorCodeFailed
}

// execute does what the command asks; only the resource command answers with a payload.
func (s *Station) execute(ctx context.Context, cmd *link.Command) (link.CommandResponsePayload, error) {
	switch cmd.CommandType {
	case link.CommandTypeRecalculateResources:
		return s.measureLoad(ctx), nil
	case link.CommandTypeCreatePlaySession:
		p, ok := cmd.CommandPayload.(*link.CreatePlaySessionPayload)
		if !ok {
			return nil, payloadError(cmd)
		}

		_, err := s.services.SessionService.CreateSession(ctx, sessions.CreateParams{
			SessionID: p.SessionID, Username: p.Username, GameID: p.GameID, GameName: p.GameName,
			InputVendor: p.InputVendor, InputProduct: p.InputProduct,
			// The screen decides the picture's size where the station allows 1440p.
			DisplayWidth: int(p.DisplayWidth), DisplayHeight: int(p.DisplayHeight),
		})

		return nil, err
	case link.CommandTypeStartPlaySession, link.CommandTypePausePlaySession, link.CommandTypeStopPlaySession:
		p, ok := cmd.CommandPayload.(*link.SessionCommandPayload)
		if !ok || p.SessionID == "" {
			return nil, payloadError(cmd)
		}

		return nil, s.sessionCommand(ctx, cmd.CommandType, p.SessionID)
	}

	return nil, errUnknownCommand
}

func (s *Station) sessionCommand(ctx context.Context, t link.CommandType, sessionID string) error {
	running := s.services.SessionService

	switch t {
	case link.CommandTypeStartPlaySession:
		// A new WebRTC connection: the offer and the candidates go to the hub through the sink.
		return running.StartStreaming(ctx, sessionID, s.signalSink)
	case link.CommandTypePausePlaySession:
		return running.PauseSession(ctx, sessionID)
	default:
		return running.StopSession(ctx, sessionID)
	}
}

// measureLoad measures the station's load anew, with its free player slots.
func (s *Station) measureLoad(ctx context.Context) *link.RecalculateResourcesResponsePayload {
	s.services.MonitoringService.ResetAndRecalculate(ctx)
	load := s.services.MonitoringService.GetCurrentLoad()

	var slots uint32
	if v, ok := load.Custom[monitoring.CustomMetricPlayerSlots]; ok && v > 0 {
		slots = uint32(v)
	}

	return &link.RecalculateResourcesResponsePayload{
		CPUUsage: load.CPU, RAMUsage: load.RAM, GpuUsage: load.GPU, NetUsage: load.NET, PlayerSlots: slots,
	}
}

func payloadError(cmd *link.Command) error {
	return fmt.Errorf("command %s has an invalid payload %T", cmd.CommandType, cmd.CommandPayload)
}

var _ streaming.SignalSink = (*hubSignalSink)(nil)
