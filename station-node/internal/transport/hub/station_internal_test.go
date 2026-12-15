package hub

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
)

var errFailed = errors.New("failed")

// failingLibrary fails every call.
type failingLibrary struct{}

func (failingLibrary) GetGames(context.Context) ([]library.Game, string, error) {
	return nil, "", errFailed
}
func (failingLibrary) ForceRescan(context.Context) error        { return errFailed }
func (failingLibrary) SetMode(context.Context, mode.Mode) error { return errFailed }

// failingSessions fails what the station asks of it, and keeps the ended-session listener.
type failingSessions struct {
	Sessions

	ended func(string)
}

func (failingSessions) HandleSignal(streaming.Signal) error { return errFailed }
func (failingSessions) SetMode(mode.Mode)                   {}
func (f *failingSessions) OnSessionEnded(fn func(string))   { f.ended = fn }
func (failingSessions) Health() sessions.Health             { return sessions.Health{} }

// newTestStation is a station of failing services on a connection to nowhere, not started.
func newTestStation(t *testing.T) (*Station, *failingSessions) {
	t.Helper()

	conn, err := grpc.NewClient("passthrough:///nowhere", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	ses := &failingSessions{}
	s := New(slog.New(slog.DiscardHandler), conn, Services{ScannerService: failingLibrary{}, SessionService: ses}, "dev")

	return s, ses
}

// A library that cannot be scanned or read is not reported; a stopping station drops a report.
func TestReports_WhatFailsIsNotReported(t *testing.T) {
	t.Parallel()

	s, _ := newTestStation(t)

	s.scanLibrary(context.Background())
	s.ReportLibrary(context.Background())
	assert.Empty(t, s.taskSendCh)

	for range cap(s.taskSendCh) {
		s.taskSendCh <- &link.Task{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.send(ctx, &link.Task{}) // returns although the queue is full
}

// An answer no one takes in time is dropped and the next command runs; a stopping station
// stops waiting.
func TestRunCommands_AnAnswerNoOneTakes(t *testing.T) {
	t.Parallel()

	for _, wait := range []time.Duration{10 * time.Millisecond, time.Hour} {
		s, _ := newTestStation(t)
		s.responseWait = wait
		s.commandSendCh = make(chan *link.CommandResponse) // no one reads it

		ctx, cancel := context.WithCancel(context.Background())

		s.wg.Add(1)

		go s.runCommands(ctx)

		s.commandRecvCh <- &link.Command{ID: "c1"}

		if wait < time.Second {
			s.commandRecvCh <- &link.Command{ID: "c2"} // taken: c1's answer was dropped

			require.Eventually(t, func() bool { return len(s.commandRecvCh) == 0 }, time.Second, 5*time.Millisecond)
		} else {
			time.Sleep(20 * time.Millisecond)
		}

		cancel()
		s.wg.Wait()
	}
}

// A full queue of ended sessions loses the report rather than blocks the session service; a
// stopping station stops forwarding.
func TestEndedSessions_AFullQueue(t *testing.T) {
	t.Parallel()

	s, ses := newTestStation(t)

	for range cap(s.endedCh) + 1 {
		ses.ended("s")
	}

	assert.Len(t, s.endedCh, cap(s.endedCh))

	for range cap(s.taskSendCh) {
		s.taskSendCh <- &link.Task{}
	}

	ctx, cancel := context.WithCancel(context.Background())

	s.wg.Add(1)

	go s.reportEndedSessions(ctx)

	time.Sleep(20 * time.Millisecond)
	cancel()
	s.wg.Wait()
}

// A signal the session refuses is logged and the next one is taken; the mode of a library that
// cannot scan is logged too.
func TestSignals_ARefusedOne(t *testing.T) {
	t.Parallel()

	s, _ := newTestStation(t)
	ctx, cancel := context.WithCancel(context.Background())

	s.wg.Add(1)

	go s.processSignals(ctx)

	s.signalRecvCh <- &link.WrtcSignalMessage{SessionID: "s", MessageType: link.WrtcSignalMessageTypeAnswer, Payload: "v=0"}

	s.signalRecvCh <- &link.WrtcSignalMessage{SessionID: "s", MessageType: link.WrtcSignalMessageTypeCandidate}

	require.Eventually(t, func() bool { return len(s.signalRecvCh) == 0 }, time.Second, 5*time.Millisecond)
	cancel()
	s.wg.Wait()

	s.applyMode(context.Background(), mode.Steam)
}

// A sink of a full channel drops the signal: pion's goroutines must not block.
func TestSignalSink_AFullChannel(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.WrtcSignalMessage)
	sink := newHubSignalSink(context.Background(), slog.New(slog.DiscardHandler), ch)

	sink.SendSignal(streaming.Signal{SessionID: "s", Type: streaming.SignalOffer, SDP: "v=0"})
	assert.Empty(t, ch)
}
