package link

import (
	"context"
	"log/slog"
	"sync"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"

	"google.golang.org/grpc"
)

// Config holds configuration for hub client.
type Config struct {
	MaxRetries     int
	RetryInterval  time.Duration
	SendTimeout    time.Duration
	ReceiveTimeout time.Duration
	MaxBackoff     time.Duration
}

// routeWait bounds the wait for the station to take a message of the hub; a later one is dropped.
const routeWait = 2 * time.Second

// Interlink is the station's gRPC link with the hub.
type Interlink struct {
	log *slog.Logger
	// routeWait bounds the wait for the station to take a message of the hub.
	routeWait time.Duration
	client    *grpc.ClientConn
	config    *Config

	// State management: the name the hub gave at the last registration and the location
	// to register with again. The streams read them from their own goroutines.
	mu          sync.Mutex
	stationName string
	location    Location

	// onReconnect runs after the command stream is attached again (OnReconnect).
	onReconnect func(ctx context.Context)
	// onMode runs after each registration with the mode the hub runs in (OnMode).
	onMode func(ctx context.Context, m mode.Mode)
	// health tells the hub at each registration what the station runs on (HealthFrom).
	health func() Health

	// Stream management
	commandStream         pb.StationNodeHub_StreamDataClient
	signalingStream       pb.GatewayHub_StreamSignalingWebRTCClient
	commandStreamCancel   context.CancelFunc
	signalingStreamCancel context.CancelFunc

	// Goroutine management
	wg sync.WaitGroup
}

// NewInterlinkService creates a new gRPC-based interlink service.
func NewInterlinkService(log *slog.Logger, client *grpc.ClientConn, config *Config) *Interlink {
	return &Interlink{
		log:       log.With(slog.String("component", "hub-link")),
		client:    client,
		config:    config,
		routeWait: routeWait,
	}
}

// OnReconnect sets fn to run each time the command stream is attached again after it broke.
// The hub drops a disconnected station's games, so fn resends them. Set it before Start.
func (c *Interlink) OnReconnect(fn func(ctx context.Context)) {
	c.onReconnect = fn
}

// OnMode sets what runs after each registration with the system's mode, which the hub tells
// the station. A hub restarted in the other mode tells it at the next registration.
func (c *Interlink) OnMode(fn func(ctx context.Context, m mode.Mode)) {
	c.onMode = fn
}

// HealthFrom sets what the station tells the hub of itself at each registration; it is read
// anew each time, a check may change between them.
func (c *Interlink) HealthFrom(fn func() Health) {
	c.health = fn
}

// Name is the name the hub gave the station at its last registration.
func (c *Interlink) Name() string { return c.name() }

func (c *Interlink) name() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.stationName
}

// Start runs the link: the outgoing messages, the command stream and the signaling stream, each
// opened again after a break, until ctx ends; Wait waits for them.
func (c *Interlink) Start(
	ctx context.Context,
	sendTasksCh <-chan *Task,
	commandRecvCh chan<- *Command,
	commandSendCh <-chan *CommandResponse,
	signalSendCh <-chan *WrtcSignalMessage,
	signalRecvCh chan<- *WrtcSignalMessage,
) {
	log := c.log.With(slog.String("op", "GrpcHubClient.Start"))
	log.InfoContext(ctx, "starting hub client communication")

	// Single aggregated send channel for stream
	aggregatedSendCh := make(chan *pb.StationMessage, 100) // todo: move to config

	// Start message aggregator - combines tasks and command responses
	c.wg.Go(func() { c.aggregateOutgoingMessages(ctx, sendTasksCh, commandSendCh, aggregatedSendCh) })

	// Start bidirectional streaming with reconnection logic
	c.wg.Go(func() {
		c.startComandStreaming(ctx, aggregatedSendCh, commandRecvCh)
	})

	// Start WebRTC signaling streaming
	c.wg.Go(func() {
		c.startSignalingStreaming(ctx, signalSendCh, signalRecvCh)
	})

	log.InfoContext(ctx, "hub client started successfully with command and signaling streams")
}

// Wait blocks until all client goroutines have stopped.
func (c *Interlink) Wait() {
	c.wg.Wait()
}

// aggregateOutgoingMessages combines task updates and command responses into single stream
// Maps domain types to protobuf types before sending.
func (c *Interlink) aggregateOutgoingMessages(
	ctx context.Context,
	tasksCh <-chan *Task,
	commandRespCh <-chan *CommandResponse,
	outCh chan<- *pb.StationMessage,
) {
	log := c.log.With(slog.String("op", "Client.aggregateOutgoingMessages"))

	for {
		select {
		case <-ctx.Done():
			log.DebugContext(ctx, "stopping message aggregator")
			return

		case domainTask := <-tasksCh:
			// The station closes the channel only after the link has stopped.
			pbTask := mapTaskToProto(domainTask)

			msg := &pb.StationMessage{
				StationName: c.name(),
				Payload: &pb.StationMessage_StationTaskData{
					StationTaskData: pbTask,
				},
			}

			select {
			case outCh <- msg:
				log.DebugContext(ctx, "task aggregated", slog.String("task_type", string(domainTask.Type)))
			case <-ctx.Done(): //coverage:ignore the station stopping while the stream's queue is full
				return
			}

		case domainResponse := <-commandRespCh:
			pbResponse := mapCommandResponseToProto(domainResponse)

			msg := &pb.StationMessage{
				StationName: c.name(),
				Payload: &pb.StationMessage_CommandResponse{
					CommandResponse: pbResponse,
				},
			}

			select {
			case outCh <- msg:
				log.DebugContext(ctx, "command response aggregated",
					slog.String("task_id", pbResponse.TaskId),
					slog.String("status", pbResponse.Status.String()))
			case <-ctx.Done(): //coverage:ignore the station stopping while the stream's queue is full
				return
			}
		}
	}
}
