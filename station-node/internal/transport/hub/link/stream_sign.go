package link

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// startSignalingStreaming manages the WebRTC signaling stream with reconnection logic
// Works with domain signaling types.
func (c *Interlink) startSignalingStreaming(
	ctx context.Context,
	signalSendCh <-chan *WrtcSignalMessage,
	signalRecvCh chan<- *WrtcSignalMessage,
) {
	log := c.log.With(slog.String("op", "GrpcHubClient.startSignalingStreaming"))
	log.InfoContext(ctx, "starting WebRTC signaling streaming to hub")

	// Implement reconnection logic with exponential backoff
	backoff := time.Second
	maxBackoff := c.config.MaxBackoff

	for {
		// Check context before attempting connection
		select {
		case <-ctx.Done():
			log.InfoContext(ctx, "stopping signaling streaming due to context cancellation")
			return
		default:
		}

		if err := c.establishSignalingStream(ctx, signalSendCh, signalRecvCh); err != nil {
			if ctx.Err() != nil { //coverage:ignore the station stopping while the stream opens
				log.InfoContext(ctx, "context canceled during signaling stream establishment")
				return
			}

			log.ErrorContext(ctx, "signaling stream ended, retrying",
				slog.Any("error", err),
				slog.String("backoff", backoff.String()),
			)

			// NotFound: the hub has not seen the station's new registration yet; the command
			// stream is about to make it, so try again soon.
			notFound := status.Code(err) == codes.NotFound

			// Exponential backoff with context-aware wait
			select {
			case <-time.After(backoff):
				if notFound {
					continue
				}

				backoff = min(backoff*2, maxBackoff)
			case <-ctx.Done():
				log.InfoContext(ctx, "context canceled during backoff")
				return
			}

			continue
		}

		// Reset backoff on successful connection
		backoff = time.Second

		log.InfoContext(ctx, "signaling stream connection established")

		// Stream was closed, will retry if context is still active
		log.WarnContext(ctx, "signaling stream connection lost, attempting to reconnect")
	}
}

// establishSignalingStream creates and manages a single signaling stream connection.
func (c *Interlink) establishSignalingStream(
	ctx context.Context,
	signalSendCh <-chan *WrtcSignalMessage,
	signalRecvCh chan<- *WrtcSignalMessage,
) error {
	log := c.log.With(slog.String("op", "GrpcHubClient.establishSignalingStream"))

	hubClient := pb.NewStationNodeHubClient(c.client)

	// The stream lives in streamCtx: canceling it ends a Send stuck on it too.
	streamCtx, cancel := context.WithCancel(ctx)

	stream, err := hubClient.StreamSignalingWebRTC(streamCtx)
	if err != nil {
		cancel()
		return apperror.Wrap(err, ErrFailedToConnectToHub)
	}

	// Store stream reference and its cancel
	c.signalingStream = stream
	c.signalingStreamCancel = cancel

	// Ensure stream is closed when function exits
	defer func() {
		if err := c.signalingStream.CloseSend(); err != nil { //coverage:ignore a client stream's CloseSend does not fail
			log.ErrorContext(ctx, "failed to close signaling stream", slog.Any("error", err))
		}

		c.signalingStream, c.signalingStreamCancel = nil, nil

		cancel()
	}()

	// Send initial handshake message to establish connection
	if err := c.signalingStream.Send(&pbWebRTC.WrtcSignalingMessage{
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

		c.handleSendSignaling(streamCtx, signalSendCh, c.signalingStream)
	}()

	go func() {
		defer streamWg.Done()
		// A broken stream stops the sender too, so the stream is established again.
		defer cancel()

		recvErr = c.handleReceiveSignaling(streamCtx, signalRecvCh, c.signalingStream)
	}()

	// Wait for context cancellation or stream error
	streamWg.Wait()

	return recvErr
}

//	╭────────────────────────────╮
//	│   Send Signaling Handling  │
//	╰────────────────────────────╯

// handleSendSignaling processes outgoing WebRTC signaling messages
// Maps domain signaling messages to protobuf before sending.
func (c *Interlink) handleSendSignaling(
	ctx context.Context,
	signalSendCh <-chan *WrtcSignalMessage,
	stream pb.StationNodeHub_StreamSignalingWebRTCClient,
) {
	log := c.log.With(slog.String("op", "GrpcHubClient.handleSendSignaling"))
	log.DebugContext(ctx, "starting send signaling handler")

	for {
		select {
		case <-ctx.Done():
			log.DebugContext(ctx, "stopping send signaling handler")
			return

		case domainMsg := <-signalSendCh:
			// The station never closes the channel: pion may still send after it stops.
			pbMsg := mapSignalingToProto(domainMsg)

			// Add station name to protobuf message
			pbMsg.StationName = c.name()

			if err := c.sendSignalingWithRetry(ctx, pbMsg, 3, stream); err != nil { //coverage:ignore the broken stream's receiver ends it first
				log.ErrorContext(ctx, "failed to send signaling message after retries",
					slog.Any("error", err),
					slog.String("session_id", pbMsg.SessionId))
				// Continue processing other messages
			}
		}
	}
}

// sendSignalingWithRetry sends signaling message with retry logic.
func (c *Interlink) sendSignalingWithRetry(
	ctx context.Context,
	msg *pbWebRTC.WrtcSignalingMessage,
	maxRetries int,
	stream pb.StationNodeHub_StreamSignalingWebRTCClient,
) error {
	return c.retry(ctx, maxRetries, func() error { return c.sendSignalingMessage(ctx, msg, stream) })
}

// sendSignalingMessage sends a single signaling message to the hub stream.
func (c *Interlink) sendSignalingMessage(
	ctx context.Context,
	msg *pbWebRTC.WrtcSignalingMessage,
	stream pb.StationNodeHub_StreamSignalingWebRTCClient,
) error {
	return sendWithin(ctx, c.config.SendTimeout, func() error { return stream.Send(msg) }, c.signalingStreamCancel)
}

//	╭────────────────────────────╮
//	│ Receive Signaling Handling │
//	╰────────────────────────────╯

// handleReceiveSignaling processes incoming WebRTC signaling messages from hub stream
// Maps protobuf signaling messages to domain before forwarding. It returns the error that
// ended the stream, or nil when the station itself stopped it.
func (c *Interlink) handleReceiveSignaling(
	ctx context.Context,
	signalRecvCh chan<- *WrtcSignalMessage,
	stream pb.StationNodeHub_StreamSignalingWebRTCClient,
) error {
	log := c.log.With(slog.String("op", "GrpcHubClient.handleReceiveSignaling"))
	log.DebugContext(ctx, "starting signaling message receiver")

	for {
		pbMsg, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil || status.Code(err) == codes.Canceled {
				log.DebugContext(ctx, "signaling stream receive canceled")
				return nil //nolint:nilerr // a canceled stream is a clean end
			}

			log.ErrorContext(ctx, "failed to receive signaling message from hub", slog.Any("error", err))

			return err
		}

		domainMsg := mapSignalingFromProto(pbMsg)

		// Forward domain signaling message to processor
		select {
		case signalRecvCh <- domainMsg:
			log.DebugContext(ctx, "routed signaling message to processor",
				slog.String("session_id", domainMsg.SessionID),
				slog.String("type", string(domainMsg.MessageType)))
		case <-ctx.Done():
			log.DebugContext(ctx, "context canceled while routing signaling message")
			return nil
		case <-time.After(c.routeWait):
			log.ErrorContext(ctx, "timeout routing signaling message to processor",
				slog.String("session_id", domainMsg.SessionID))
		}
	}
}
