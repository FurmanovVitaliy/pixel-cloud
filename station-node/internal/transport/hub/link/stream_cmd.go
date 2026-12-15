package link

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// startComandStreaming manages the main streaming loop with reconnection logic
// Receives domain command channel and maps from protobuf.
func (c *Interlink) startComandStreaming(
	ctx context.Context,
	sendCh <-chan *pb.StationMessage,
	commandRecvCh chan<- *Command,
) {
	log := c.log.With(slog.String("op", "GrpcHubClient.startComandStreaming"))
	log.InfoContext(ctx, "starting command streaming to hub")

	// Implement reconnection logic with exponential backoff
	backoff := time.Second
	maxBackoff := c.config.MaxBackoff
	attachedBefore := false

	for {
		// Check context before attempting connection
		select {
		case <-ctx.Done():
			log.InfoContext(ctx, "stopping command streaming due to context cancellation")
			return
		default:
		}

		attached := false

		onAttached := func() {
			attached = true

			if attachedBefore && c.onReconnect != nil {
				c.onReconnect(ctx)
			}

			attachedBefore = true
		}
		if err := c.establishStream(ctx, sendCh, commandRecvCh, onAttached); err != nil {
			if ctx.Err() != nil { //coverage:ignore the station stopping while the stream opens
				log.InfoContext(ctx, "context canceled during stream establishment")
				return
			}

			if c.registeredAgain(ctx, log, err) {
				backoff = time.Second
				continue
			}

			if attached {
				// The stream worked; a new one is worth trying soon.
				backoff = time.Second
			}

			log.ErrorContext(ctx, "command stream ended, retrying",
				slog.Any("error", err),
				slog.String("backoff", backoff.String()),
			)

			// Exponential backoff with context-aware wait
			if !waitBackoff(ctx, log, &backoff, maxBackoff) {
				return
			}

			continue
		}

		// Reset backoff on successful connection
		backoff = time.Second

		log.InfoContext(ctx, "command stream connection established")

		// Stream was closed, will retry if context is still active
		log.WarnContext(ctx, "command stream connection lost, attempting to reconnect")
	}
}

// registeredAgain registers the station again when the stream ended because the hub has
// restarted and forgotten it; it tells whether that worked.
func (c *Interlink) registeredAgain(ctx context.Context, log *slog.Logger, err error) bool {
	if status.Code(err) != codes.NotFound {
		return false
	}

	log.WarnContext(ctx, "hub does not know the station, registering again", slog.Any("error", err))

	regErr := c.registerAgain(ctx)
	if regErr == nil {
		return true
	}

	log.ErrorContext(ctx, "failed to register the station again", slog.Any("error", regErr))

	return false
}

// waitBackoff waits out the backoff and doubles it up to maxBackoff; false when ctx is done
// first.
func waitBackoff(ctx context.Context, log *slog.Logger, backoff *time.Duration, maxBackoff time.Duration) bool {
	select {
	case <-time.After(*backoff):
		*backoff = min(*backoff*2, maxBackoff)
		return true
	case <-ctx.Done():
		log.InfoContext(ctx, "context canceled during backoff")
		return false
	}
}

// establishStream creates and manages a single stream connection. It returns when the
// stream ends, with the error that ended it; onAttached runs once the handshake is sent.
func (c *Interlink) establishStream(
	ctx context.Context,
	sendCh <-chan *pb.StationMessage,
	commandRecvCh chan<- *Command,
	onAttached func(),
) error {
	log := c.log.With(slog.String("op", "GrpcHubClient.establishStream"))

	hubClient := pb.NewStationNodeHubClient(c.client)

	// The stream lives in streamCtx: canceling it ends a Send stuck on it too.
	streamCtx, cancel := context.WithCancel(ctx)

	stream, err := hubClient.StreamData(streamCtx)
	if err != nil {
		cancel()
		return apperror.Wrap(err, ErrFailedToConnectToHub)
	}

	// Store stream reference and its cancel
	c.commandStream = stream
	c.commandStreamCancel = cancel

	// Ensure stream is closed when function exits
	defer func() {
		if err := c.commandStream.CloseSend(); err != nil { //coverage:ignore a client stream's CloseSend does not fail
			log.ErrorContext(ctx, "failed to close stream", slog.Any("error", err))
		}

		c.commandStream, c.commandStreamCancel = nil, nil

		cancel()
	}()

	// Send initial handshake message to establish connection
	if err := c.commandStream.Send(&pb.StationMessage{
		StationName: c.name(),
	}); err != nil { //coverage:ignore a stream the hub refuses fails its first Recv, not its first Send
		return apperror.Wrap(err, ErrMessageSendFailed)
	}

	log.DebugContext(ctx, "initial handshake sent")

	// Start send and receive goroutines with proper cleanup
	var streamWg sync.WaitGroup
	defer streamWg.Wait()

	var recvErr error

	streamWg.Add(2)
	go func() {
		defer streamWg.Done()

		c.handleSendMessages(streamCtx, sendCh, c.commandStream)
	}()

	go func() {
		defer streamWg.Done()
		// A broken stream stops the sender too, so the stream is established again.
		defer cancel()

		recvErr = c.handleReceiveMessages(streamCtx, commandRecvCh, c.commandStream)
	}()

	onAttached()

	// Wait for context cancellation or stream error
	streamWg.Wait()

	return recvErr
}

//	╭────────────────────────────╮
//	│      Send Msg Handling     │
//	╰────────────────────────────╯

// handleSendMessages processes outgoing messages with improved reliability.
func (c *Interlink) handleSendMessages(
	ctx context.Context,
	sendCh <-chan *pb.StationMessage,
	stream pb.StationNodeHub_StreamDataClient,
) {
	log := c.log.With(slog.String("op", "GrpcHubClient.handleSendMessages"))
	log.DebugContext(ctx, "starting send message handler")

	for {
		select {
		case <-ctx.Done():
			log.DebugContext(ctx, "stopping send message handler")
			return

		case msg := <-sendCh:
			// A send that fails three times is a broken stream: its receiver ends it and the link
			// opens a new one; the message is lost.
			if err := c.sendWithRetry(ctx, msg, 3, stream); err != nil { //coverage:ignore the broken stream's receiver ends it first
				log.ErrorContext(ctx, "failed to send message after retries", slog.Any("error", err))
			}
		}
	}
}

// sendWithRetry sends message with retry logic.
func (c *Interlink) sendWithRetry(ctx context.Context, msg *pb.StationMessage, maxRetries int, stream pb.StationNodeHub_StreamDataClient) error {
	return c.retry(ctx, maxRetries, func() error { return c.sendMessage(ctx, msg, stream) })
}

// sendMessage sends a single message to the hub stream.
func (c *Interlink) sendMessage(ctx context.Context, msg *pb.StationMessage, stream pb.StationNodeHub_StreamDataClient) error {
	return sendWithin(ctx, c.config.SendTimeout, func() error { return stream.Send(msg) }, c.commandStreamCancel)
}

//	╭────────────────────────────╮
//	│    Receive Msg Handling    │
//	╰────────────────────────────╯

// handleReceiveMessages processes incoming messages from hub stream
// Maps protobuf commands to domain commands before forwarding. It returns the error that
// ended the stream, or nil when the station itself stopped it.
func (c *Interlink) handleReceiveMessages(
	ctx context.Context,
	commandCh chan<- *Command,
	stream pb.StationNodeHub_StreamDataClient,
) error {
	log := c.log.With(slog.String("op", "GrpcHubClient.handleReceiveMessages"))
	log.DebugContext(ctx, "starting hub message receiver")

	for {
		msg, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil || status.Code(err) == codes.Canceled {
				log.DebugContext(ctx, "stream receive canceled")
				return nil //nolint:nilerr // a canceled stream is a clean end
			}

			log.ErrorContext(ctx, "failed to receive message from hub", slog.Any("error", err))

			return err
		}

		// Route message based on payload type
		switch payload := msg.Payload.(type) {
		case *pb.HubMessage_Command:
			// Map protobuf command to domain command
			// A command without its body comes over the wire as an empty one: CMD-000.
			domainCmd := mapCommandFromProto(payload.Command)

			// Forward domain command to command processor
			select {
			case commandCh <- domainCmd:
				log.DebugContext(ctx, "routed command to processor",
					slog.String("task_id", domainCmd.ID),
					slog.String("command_type", string(domainCmd.CommandType)))
			case <-ctx.Done():
				log.DebugContext(ctx, "context canceled while routing command")
				return nil
			case <-time.After(c.routeWait):
				log.ErrorContext(ctx, "timeout routing command to processor",
					slog.String("task_id", domainCmd.ID))
			}

		default:
			log.WarnContext(ctx, "received unsupported hub message type")
		}
	}
}

// retry calls send up to maxRetries times while it fails with a retryable error, waiting one
// second more before each new attempt.
func (c *Interlink) retry(ctx context.Context, maxRetries int, send func() error) error {
	var lastErr error

	for attempt := range maxRetries {
		if err := send(); err != nil {
			lastErr = err

			if !c.isRetryableError(err) {
				return err
			}

			// Wait before retry with exponential backoff
			backoff := time.Duration(attempt+1) * time.Second
			select {
			case <-time.After(backoff):
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		return nil // Success
	}

	return lastErr
}
