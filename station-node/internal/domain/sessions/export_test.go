package sessions

import (
	"context"
	"time"
)

// KeepLogs lets the tests keep a session's logs the way the end of a session does.
var KeepLogs = keepLogs

const KeptLogBytes = keptLogBytes

// ParseKeys lets the tests read a keys message the way the keys channel does.
var ParseKeys = parseKeys

// SetReportSources lets the tests give a report of a failed session a kernel journal and a station
// version of their own, instead of the host's journalctl and a hash of the test binary.
func (s *Service) SetReportSources(kernel func(context.Context, time.Time) []byte, binary func() string) {
	s.kernelLines, s.binaryVersion = kernel, binary
}

// SetJournalReadable lets the tests say whether the station reads the kernel's journal.
func (s *Service) SetJournalReadable(readable bool) {
	s.journalReadable = func() bool { return readable }
}

// SetSignInEvery lets the tests see a renewed Steam sign-in sooner.
func (s *Service) SetSignInEvery(d time.Duration) { s.signInEvery = d }

// WantSteam asks for an update of the station's Steam client now.
func (s *Service) WantSteam() { s.wantSteam() }

// RunSteamUpdate runs one update of the station's Steam client.
func (s *Service) RunSteamUpdate(ctx context.Context) error { return s.runSteamUpdate(ctx) }

// SetEncodersRetry lets the tests see a failed check of the session image's encoders made again sooner.
func (s *Service) SetEncodersRetry(d time.Duration) { s.encodersRetry = d }
