package panel

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
)

// vpsTimeout bounds one exchange with the VPS: ssh itself gives up connecting after 10 s.
const vpsTimeout = time.Minute

// peerResult is what became of a station's peer on the VPS.
type peerResult struct {
	Name string
	// Action is "add" or "remove".
	Action string
	Done   bool
	// NoVPS: the settings name no VPS; the owner changes the peer by hand.
	NoVPS bool
	// Warn is a change in wg0.conf the running interface did not take.
	Warn string
	Err  string
}

// peer adds or removes a station's peer on the VPS and records it.
func (s *Server) peer(ctx context.Context, name, action string) peerResult {
	res := peerResult{Name: name, Action: action}
	if !trust.StationName.MatchString(name) {
		res.Err = "no such station"
		return res
	}

	sh, err := s.shell()
	if errors.Is(err, ownerdir.ErrNoVPS) {
		res.NoVPS = true
		return res
	}

	if err == nil {
		localCtx, cancel := context.WithTimeout(ctx, vpsTimeout)
		defer cancel()

		if action == "add" {
			var data []byte
			if data, err = os.ReadFile(filepath.Join(s.dir.Path(), outDir, name+".peer")); err == nil { //nolint:gosec // owner/peer config path, not external input
				_, err = vps.RemotePeerAdd(localCtx, sh, data)
			}
		} else {
			err = vps.RemotePeerRemove(localCtx, sh, name)
		}
	}

	e := entry{Action: "peer-" + action, Station: name}

	switch {
	case errors.Is(err, vps.ErrNotLive):
		res.Done, res.Warn, e.Error = true, err.Error(), err.Error()
	case err != nil:
		res.Err, e.Error = err.Error(), err.Error()
	default:
		res.Done = true
	}

	if jerr := s.journal.add(e); jerr != nil && res.Err == "" {
		res.Warn = strings.TrimSpace(res.Warn + " The journal was not written: " + jerr.Error())
	}

	return res
}

func (s *Server) peerAddAgain(w http.ResponseWriter, r *http.Request) {
	s.part(w, "peer", s.peer(r.Context(), r.PostFormValue("name"), "add"))
}

func (s *Server) peerRemoveAgain(w http.ResponseWriter, r *http.Request) {
	s.part(w, "peer", s.peer(r.Context(), r.PostFormValue("name"), "remove"))
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	s.showSettings(w, "", "")
}

func (s *Server) showSettings(w http.ResponseWriter, saved, failed string) {
	settings, err := s.dir.Settings()
	if err != nil && failed == "" {
		failed = err.Error()
	}

	s.show(w, "settings", map[string]any{
		"Settings": settings, "HasPassword": s.dir.HasResticPassword(), "Saved": saved, "Failed": failed,
	})
}

// saveSettings takes the form's values over the saved settings; a value the form does not
// carry, as the backup key, stays.
func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.dir.Settings()
	if err != nil {
		s.showSettings(w, "", err.Error())
		return
	}

	settings.VPS = strings.TrimSpace(r.PostFormValue("vps"))
	settings.Repo = strings.TrimSpace(r.PostFormValue("repo"))
	settings.Site = strings.TrimSpace(r.PostFormValue("site"))
	settings.Restic = strings.TrimSpace(r.PostFormValue("restic"))
	// A number that does not read is refused, never taken as 0: forget --prune would drop the
	// snapshots no longer kept.
	for _, keep := range []struct {
		name string
		to   *int
	}{{"daily", &settings.KeepDaily}, {"weekly", &settings.KeepWeekly}, {"monthly", &settings.KeepMonthly}} {
		n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("keep_" + keep.name)))
		if err != nil || n < 0 {
			s.part(w, "error", "the "+keep.name+" snapshots kept: a whole number, 0 or more")
			return
		}

		*keep.to = n
	}

	if err := s.dir.SaveSettings(settings); err != nil {
		s.fail(w, entry{Action: "settings"}, err)
		return
	}

	s.record(w, entry{Action: "settings"})
	s.part(w, "saved", "Settings saved.")
}

// saveResticPassword keeps the backups' password; it is never shown again.
func (s *Server) saveResticPassword(w http.ResponseWriter, r *http.Request) {
	if err := s.dir.SetResticPassword(r.PostFormValue("password")); err != nil {
		s.fail(w, entry{Action: "restic-password"}, err)
		return
	}

	s.record(w, entry{Action: "restic-password"})
	s.part(w, "saved", "The restic password is set.")
}

// maxVPSOutput bounds what the panel keeps of a command's output on the VPS.
const maxVPSOutput = 64 << 10

// cappedBuffer keeps the first bytes of what is written to it.
type cappedBuffer struct {
	strings.Builder
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.Len(); room > 0 {
		if len(p) > room {
			b.Builder.Write(p[:room])
		} else {
			b.Builder.Write(p)
		}
	}

	return len(p), nil
}

func (s *Server) vpsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}

	sh, err := s.shell()
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), vpsTimeout)
		defer cancel()

		var locked bool
		if locked, err = vps.VolumeState(ctx, sh); err == nil {
			data["Locked"] = locked
		}
	}

	if errors.Is(err, ownerdir.ErrNoVPS) {
		data["NoVPS"] = true
	} else if err != nil {
		data["Failed"] = err.Error()
	}

	s.show(w, "vps", data)
}

// unlock opens the VPS's volume. The passphrase lives for this request only: it is neither
// kept, shown nor written in the journal.
func (s *Server) unlock(w http.ResponseWriter, r *http.Request) {
	passphrase := []byte(r.PostFormValue("passphrase"))

	sh, err := s.shell()
	if err != nil {
		s.fail(w, entry{Action: "unlock"}, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	out := &cappedBuffer{limit: maxVPSOutput}
	err = vps.Unlock(ctx, sh, passphrase, out)
	clear(passphrase)

	if err != nil {
		s.part(w, "output", out.String())
		s.fail(w, entry{Action: "unlock"}, err)

		return
	}

	s.record(w, entry{Action: "unlock"})
	s.part(w, "saved", "The volume is open and PixelCloud started.")
	s.part(w, "output", out.String())
}
