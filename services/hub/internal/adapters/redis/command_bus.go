package redis

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

func stationCommandChannel(stationID string) string {
	return "hub:cmd:station:" + stationID
}

func commandReplyChannel(cmdID string) string {
	return "hub:cmd:reply:" + cmdID
}

type wireCommand struct {
	ReplyTo     string                             `json:"reply_to"`
	ID          string                             `json:"id"`
	Priority    int32                              `json:"priority"`
	TimeoutNS   int64                              `json:"timeout_ns"`
	MaxRetries  int32                              `json:"max_retries"`
	CommandType stations.CommandType               `json:"command_type"`
	CreatePlay  *stations.CreatePlaySessionPayload `json:"create_play,omitempty"`
	SessionCmd  *stations.SessionCommandPayload    `json:"session_cmd,omitempty"`
}

type wireCommandReply struct {
	Response  *stations.CommandResponse `json:"response,omitempty"`
	ErrorKind string                    `json:"error_kind,omitempty"`
	ErrorMsg  string                    `json:"error_msg,omitempty"`
	ErrorSvc  string                    `json:"error_svc,omitempty"`
	ErrorCode string                    `json:"error_code,omitempty"`
}

// CommandBus routes station commands across hub instances over Redis Pub/Sub.
type CommandBus struct {
	log    *slog.Logger
	client redisClient.RedisClient
}

// NewCommandBus creates a Redis Pub/Sub command bus.
func NewCommandBus(log *slog.Logger, client redisClient.RedisClient) *CommandBus {
	return &CommandBus{log: log, client: client}
}

// SubscribeStation listens on stationID's Redis command channel and dispatches incoming
// commands to handler, publishing each result back to the caller's reply channel.
func (b *CommandBus) SubscribeStation(
	ctx context.Context,
	stationID string,
	handler func(context.Context, *stations.CommandMessage) (*stations.CommandResponse, error),
) func() {
	subCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	pubsub := b.client.Subscribe(subCtx, stationCommandChannel(stationID))
	// Wait for subscription confirmation before returning so callers cannot race ahead.
	_, _ = pubsub.Receive(subCtx)

	var wg sync.WaitGroup

	wg.Go(func() {
		defer func() { _ = pubsub.Close() }()

		ch := pubsub.Channel()

		for {
			select {
			case <-subCtx.Done():
				return
			case msg, ok := <-ch:
				if !ok { //coverage:ignore pubsub channel closed on shutdown
					return
				}

				var req wireCommand
				if err := json.Unmarshal([]byte(msg.Payload), &req); err != nil {
					b.log.WarnContext(subCtx, "invalid command on bus", slog.Any("error", err))
					continue
				}

				cmd := req.toDomain()

				wg.Go(func() {
					resp, err := handler(subCtx, cmd)
					reply := encodeReply(resp, err)

					data, mErr := json.Marshal(reply)
					if mErr != nil { //coverage:ignore wireCommandReply is plain JSON fields
						return
					}

					pubCtx, pubCancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer pubCancel()

					_ = b.client.Publish(pubCtx, req.ReplyTo, string(data))
				})
			}
		}
	})

	return func() {
		cancel()

		_ = pubsub.Close()

		wg.Wait()
	}
}

// SendCommand publishes cmd to stationID's command channel and waits for the owning hub
// instance to reply.
func (b *CommandBus) SendCommand(ctx context.Context, stationID string, cmd *stations.CommandMessage) (*stations.CommandResponse, error) {
	replyTo := commandReplyChannel(cmd.ID)

	pubsub := b.client.Subscribe(ctx, replyTo)
	defer func() { _ = pubsub.Close() }()

	if _, err := pubsub.Receive(ctx); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(encodeCommand(replyTo, cmd))
	if err != nil { //coverage:ignore wireCommand is plain JSON fields
		return nil, err
	}

	if err := b.client.Publish(ctx, stationCommandChannel(stationID), string(payload)); err != nil { //coverage:ignore Redis failing between Subscribe and Publish
		return nil, err
	}

	waitTimeout := cmd.Timeout
	if waitTimeout <= 0 {
		waitTimeout = 30 * time.Second
	}
	// Give the owning hub slightly longer than cmd.Timeout to account for retries/transport.
	timer := time.NewTimer(waitTimeout + 5*time.Second)
	defer timer.Stop()

	ch := pubsub.Channel()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C: //coverage:ignore timeout guard above cmd.Timeout
		return nil, stations.ErrCommandTimeout
	case msg, ok := <-ch:
		if !ok { //coverage:ignore pubsub channel closed on disconnect
			return nil, stations.ErrStationDisconnected
		}

		var reply wireCommandReply
		if err := json.Unmarshal([]byte(msg.Payload), &reply); err != nil {
			return nil, err
		}

		return decodeReply(reply)
	}
}

func encodeCommand(replyTo string, cmd *stations.CommandMessage) wireCommand {
	w := wireCommand{
		ReplyTo:     replyTo,
		ID:          cmd.ID,
		Priority:    cmd.Priority,
		TimeoutNS:   int64(cmd.Timeout),
		MaxRetries:  cmd.MaxRetries,
		CommandType: cmd.CommandType,
	}

	switch p := cmd.Payload.(type) {
	case stations.CreatePlaySessionPayload:
		cp := p
		w.CreatePlay = &cp
	case stations.SessionCommandPayload:
		sp := p
		w.SessionCmd = &sp
	}

	return w
}

func (w wireCommand) toDomain() *stations.CommandMessage {
	cmd := &stations.CommandMessage{
		ID:          w.ID,
		Priority:    w.Priority,
		Timeout:     time.Duration(w.TimeoutNS),
		MaxRetries:  w.MaxRetries,
		CommandType: w.CommandType,
	}

	switch {
	case w.CreatePlay != nil:
		cmd.Payload = *w.CreatePlay
	case w.SessionCmd != nil:
		cmd.Payload = *w.SessionCmd
	default:
		cmd.Payload = stations.RecalculateResourcesPayload{}
	}

	return cmd
}

func encodeReply(resp *stations.CommandResponse, err error) wireCommandReply {
	if err == nil {
		return wireCommandReply{Response: resp}
	}

	r := wireCommandReply{Response: resp, ErrorMsg: err.Error()}

	switch {
	case errors.Is(err, stations.ErrStationNotFound):
		r.ErrorKind = "not_found"
	case errors.Is(err, stations.ErrStationDisconnected):
		r.ErrorKind = "not_connected"
	case errors.Is(err, stations.ErrCommandTimeout):
		r.ErrorKind = "timeout"
	default:
		if appErr, ok := errors.AsType[*apperror.AppError](err); ok {
			r.ErrorKind = "apperror"
			r.ErrorSvc = appErr.Service
			r.ErrorCode = appErr.Code
			r.ErrorMsg = appErr.Message
		} else {
			r.ErrorKind = "error"
		}
	}

	return r
}

func decodeReply(r wireCommandReply) (*stations.CommandResponse, error) {
	switch r.ErrorKind {
	case "":
		return r.Response, nil
	case "not_found":
		return r.Response, stations.ErrStationNotFound
	case "not_connected":
		return r.Response, stations.ErrStationDisconnected
	case "timeout":
		return r.Response, stations.ErrCommandTimeout
	case "apperror":
		return r.Response, apperror.New(r.ErrorSvc, r.ErrorCode, r.ErrorMsg)
	default:
		return r.Response, errors.New(r.ErrorMsg)
	}
}
