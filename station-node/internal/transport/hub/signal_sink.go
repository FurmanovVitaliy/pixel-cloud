package hub

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
)

// hubSignalSink sends the offer and the candidates of session streams to the hub.
// It is called from pion goroutines, so it never blocks: a message that cannot be
// queued is dropped.
type hubSignalSink struct {
	ctx context.Context //nolint:containedctx // the stream's context the sink sends under
	log *slog.Logger
	ch  chan<- *link.WrtcSignalMessage
}

func newHubSignalSink(ctx context.Context, log *slog.Logger, ch chan<- *link.WrtcSignalMessage) *hubSignalSink {
	return &hubSignalSink{ctx: ctx, log: log, ch: ch}
}

func (s *hubSignalSink) SendSignal(signal streaming.Signal) {
	msg := &link.WrtcSignalMessage{SessionID: signal.SessionID}
	switch signal.Type {
	case streaming.SignalOffer:
		msg.MessageType = link.WrtcSignalMessageTypeOffer
		msg.Payload = signal.SDP
	case streaming.SignalCandidate:
		msg.MessageType = link.WrtcSignalMessageTypeCandidate
		msg.Payload = signal.Candidate
		msg.SDPMid = signal.SDPMid
		msg.SDPMLineIndex = signal.SDPMLineIndex
	default:
		// The end of gathering is local: the player learns nothing from it.
		return
	}

	// Checked first so that a stopped station never sends, even with room in the channel.
	if s.ctx.Err() != nil {
		return
	}

	select {
	case s.ch <- msg:
	case <-s.ctx.Done(): //coverage:ignore a station stopping between the check above and this send
	default:
		s.log.WarnContext(s.ctx, "signaling send channel is full, dropping message",
			slog.String("session_id", signal.SessionID),
			slog.String("type", string(signal.Type)))
	}
}
