package sessions

import (
	"context"
	"os/exec"
	"time"
)

// The station tells the hub at each registration what it runs on and what of it is not ready, for
// the owner's panel: the owner cannot look at a station of someone else.

// journalTimeout bounds the check that the journal can be read.
const journalTimeout = 5 * time.Second

// Health is what the station runs on and what keeps a part of it off.
type Health struct {
	// Versions are those of the reports: the station's binary, the session image, the kernel, the
	// GPU's driver.
	Versions map[string]string
	// Problems say in a sentence each what is not ready; none when all is.
	Problems []string
}

// Health checks the station now.
func (s *Service) Health() Health {
	h := Health{Versions: s.versions()}

	if s.cfg.MaxSessions == 0 {
		return h
	}

	for _, p := range s.probes {
		if err := p.Check(); err != nil {
			h.Problems = append(h.Problems, p.Name+": "+err.Error())
		}
	}

	if problem := s.encoderProblem(); problem != "" {
		h.Problems = append(h.Problems, problem)
	}

	if s.steamInput == nil {
		h.Problems = append(h.Problems, "Steam Input is off: the station runs no steam input driver")
	} else if err := s.steamInput.Ready(); err != nil {
		h.Problems = append(h.Problems, "Steam Input is off: "+err.Error())
	}

	if !s.journalReadable() {
		h.Problems = append(h.Problems, "the reports of failed sessions go without the kernel's lines: the station cannot read the journal")
	}

	return h
}

// journalReadable tells whether the station reads the kernel's lines of the journal: a member of
// systemd-journal does, another user gets none and journalctl fails.
func journalReadable() bool {
	ctx, cancel := context.WithTimeout(context.Background(), journalTimeout)
	defer cancel()

	return exec.CommandContext(ctx, "journalctl", "--dmesg", "--quiet", "--no-pager", "--lines=1").Run() == nil
}
