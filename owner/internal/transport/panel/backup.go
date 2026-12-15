package panel

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/backup"
)

func (s *Server) backupPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Timer": s.dir.TimerActive()}

	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()

	snaps, err := s.dir.Snapshots(ctx)
	if err != nil {
		data["Failed"] = err.Error()
	} else {
		data["Snapshots"] = snaps
		data["Stale"] = backup.Stale(snaps, time.Now())
	}

	s.show(w, "backup", data)
}

// backupInit makes the settings' restic repository.
func (s *Server) backupInit(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	out := &cappedBuffer{limit: maxVPSOutput}
	if err := s.dir.InitRestic(ctx, out); err != nil {
		s.part(w, "output", out.String())
		s.fail(w, entry{Action: "restic-init"}, err)

		return
	}

	s.record(w, entry{Action: "restic-init"})
	s.part(w, "saved", "The restic repository is made.")
}

// backupKey makes the backup key and puts it on the VPS, where it runs only the backup.
func (s *Server) backupKey(w http.ResponseWriter, r *http.Request) {
	line, err := s.dir.MakeBackupKey()
	if err != nil {
		s.fail(w, entry{Action: "backup-key"}, err)
		return
	}

	sh, err := s.shell()
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), vpsTimeout)
		defer cancel()

		err = vps.InstallBackupKey(ctx, sh, line)
	}

	if err != nil {
		s.fail(w, entry{Action: "backup-key"}, err)
		return
	}

	s.record(w, entry{Action: "backup-key"})
	s.part(w, "saved", "The backup key is on the VPS; it can run only the backup there.")
}

// backupTimer installs the daily timer for this pixel-cloud-owner.
func (s *Server) backupTimer(w http.ResponseWriter, r *http.Request) {
	exe, err := os.Executable()
	if err == nil {
		err = s.dir.InstallTimer(exe)
	}

	if err != nil {
		s.fail(w, entry{Action: "backup-timer"}, err)
		return
	}

	s.record(w, entry{Action: "backup-timer"})
	s.part(w, "saved", "The backup runs once a day; a day the PC was off is made up for when it is on.")
}
