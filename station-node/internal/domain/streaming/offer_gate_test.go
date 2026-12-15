package streaming

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type recordingSink struct{ signals []Signal }

func (r *recordingSink) SendSignal(signal Signal) { r.signals = append(r.signals, signal) }

func types(signals []Signal) []SignalType {
	out := make([]SignalType, 0, len(signals))
	for _, s := range signals {
		out = append(out, s.Type)
	}

	return out
}

func TestOfferGate_SendsCandidatesGatheredBeforeTheOfferAfterIt(t *testing.T) {
	t.Parallel()

	sink := &recordingSink{}
	gate := &offerGate{sink: sink}

	gate.SendSignal(Signal{Type: SignalCandidate, Candidate: "a"})
	gate.SendSignal(Signal{Type: SignalCandidate, Candidate: "b"})
	assert.Empty(t, sink.signals, "nothing may precede the offer")

	gate.Open(Signal{Type: SignalOffer})
	gate.SendSignal(Signal{Type: SignalCandidate, Candidate: "c"})
	gate.SendSignal(Signal{Type: SignalGatheringComplete})

	assert.Equal(t, []SignalType{SignalOffer, SignalCandidate, SignalCandidate, SignalCandidate, SignalGatheringComplete}, types(sink.signals))
	assert.Equal(t, "a", sink.signals[1].Candidate)
	assert.Equal(t, "b", sink.signals[2].Candidate)
	assert.Equal(t, "c", sink.signals[3].Candidate)
}
