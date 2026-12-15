package sessions_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeReporter keeps the reports the service sends.
type fakeReporter struct {
	mu   sync.Mutex
	sent []sessions.Report
}

func (f *fakeReporter) Report(_ context.Context, r sessions.Report) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.sent = append(f.sent, r)

	return nil
}

func (f *fakeReporter) reports() []sessions.Report {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]sessions.Report(nil), f.sent...)
}

// A container that ends by itself with a code other than 0 sends the hub a report; so does one that
// ends soon after the start, as a game that crashes at once.
func TestReport_AFailedContainerIsReported(t *testing.T) {
	t.Parallel()

	for name, code := range map[string]int{"exit code 1": 1, "code 0 right after the start": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			resources, runner := newFakeResources(t), newFakeRunner()
			runner.exitCode = code
			svc, _ := newService(t, 1, resources, runner)
			reporter := &fakeReporter{}
			svc.WithReports(reporter)

			session, err := start(context.Background(), svc, createParams("session-1", "alice"))
			require.NoError(t, err)

			runner.exit(session.ContainerID)

			require.Eventually(t, func() bool { return len(reporter.reports()) == 1 }, time.Second, 5*time.Millisecond)

			r := reporter.reports()[0]
			assert.Equal(t, "session-1", r.SessionID)
			assert.Equal(t, "exit", r.Reason)
			assert.Equal(t, code, r.ExitCode)
			assert.NotEmpty(t, r.Versions["station"])
		})
	}
}

// A session the hub or the player stops is no failure.
func TestReport_AStoppedSessionIsNotReported(t *testing.T) {
	t.Parallel()

	resources, runner := newFakeResources(t), newFakeRunner()
	runner.exitCode = 137
	svc, _ := newService(t, 1, resources, runner)
	reporter := &fakeReporter{}
	svc.WithReports(reporter)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, reporter.reports())
}
