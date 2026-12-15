package panel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/hubadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// acceptAction is the action name the panel records for Accept.
const acceptAction = "accept"

// outDir is where the panel keeps the files it made, in the owner's directory: the owner
// downloads them again without making them again.
const outDir = "out"

// show renders a whole page, or the setup page while the directory has no register.
func (s *Server) show(w http.ResponseWriter, name string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}

	reg, err := s.dir.Registry()
	if err != nil {
		name, data = "setup", map[string]any{"Error": err.Error()}
	} else {
		data["Reg"] = reg
	}

	data["Nav"], data["Dir"] = name, s.dir.Path()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if err := s.pages[name].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// part renders a piece of a page htmx puts in place.
func (s *Server) part(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if err := s.parts.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// record writes the action in the journal; a journal that cannot be written is said on the
// page, not dropped.
func (s *Server) record(w http.ResponseWriter, e entry) {
	if err := s.journal.add(e); err != nil {
		s.part(w, "error", "the journal was not written: "+err.Error())
	}
}

// fail tells the owner an action failed and records it.
func (s *Server) fail(w http.ResponseWriter, e entry, err error) {
	e.Error = err.Error()
	s.part(w, "error", err.Error())
	s.record(w, e)
}

// toOut delivers an operation's files to the panel's directory of made files.
func (s *Server) toOut(name string, data []byte) error {
	dir := filepath.Join(s.dir.Path(), outDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, name), data, 0o600)
}

func (s *Server) stationsPage(w http.ResponseWriter, r *http.Request) {
	reg, err := s.dir.Registry()
	if err != nil {
		s.show(w, "stations", nil)
		return
	}

	s.show(w, "stations", map[string]any{"View": s.stationsView(r.Context(), reg)})
}

// revoke takes a station issued by a ticket (the older flow) out of the register and its peer
// off the VPS. A station from an account page is banned instead.
func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	name := r.PostFormValue("name")
	if err := s.dir.Revoke(name); err != nil {
		s.fail(w, entry{Action: "revoke", Station: name}, err)
		return
	}

	s.record(w, entry{Action: "revoke", Station: name})
	s.stationsDone(w, r, "revoked", name, s.peer(r.Context(), name, "remove"))
}

// enrolled finds the station by its id among the hub's.
func (s *Server) enrolled(ctx context.Context, id string) (hubClient, hubadmin.Enrolled, error) {
	hub, err := s.hub(ctx)
	if err != nil {
		return nil, hubadmin.Enrolled{}, err
	}

	all, err := hub.Enrolled(ctx)
	if err != nil {
		s.hubConn.forget(err)
		return nil, hubadmin.Enrolled{}, err
	}

	for i := range all {
		if all[i].ID == id {
			return hub, all[i], nil
		}
	}

	return nil, hubadmin.Enrolled{}, errors.New("the hub has no such station")
}

// accept lets a waiting station in: an address in the register, its peer on the VPS,
// then the hub tells the station how to connect. Without the peer the hub is not told: the
// station would wait for a tunnel that does not let it in.
func (s *Server) accept(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout+vpsTimeout)
	defer cancel()

	hub, e, err := s.enrolled(ctx, r.PostFormValue("id"))
	if err != nil {
		s.fail(w, entry{Action: acceptAction}, err)
		return
	}

	cert, err := s.dir.CertifyStation(e.Name, e.Identity, e.Fingerprint, r.PostFormValue("trusted") == "on")
	if err != nil {
		s.fail(w, entry{Action: acceptAction, Station: e.Name}, err)
		return
	}

	admission, err := s.dir.Admit(e.Name, e.WireGuard, s.toOut)
	if err != nil {
		s.fail(w, entry{Action: acceptAction, Station: e.Name}, err)
		return
	}

	admission.StationCert = cert

	peer := s.peer(ctx, e.Name, "add")
	if !peer.Done {
		s.part(w, "peer", peer)
		s.part(w, "error", e.Name+" is not accepted yet: its peer is not on the VPS. Accept it again once the VPS answers.")

		return
	}

	if err := hub.AcceptStation(ctx, e.ID, admission); err != nil {
		s.hubConn.forget(err)
		s.fail(w, entry{Action: acceptAction, Station: e.Name}, fmt.Errorf("the peer is on the VPS, but the hub was not told: %w; accept it again", err))

		return
	}

	s.record(w, entry{Action: acceptAction, Station: e.Name})
	s.stationsDone(w, r, "accepted", e.Name, peer)
}

// trust signs the certificate of an accepted station again, trusted with the players' Steam
// sign-in or not; the hub hands the new one to the next session's browser.
func (s *Server) trust(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	trusted := r.PostFormValue("trusted") == "1"

	action := "distrust"
	if trusted {
		action = "trust"
	}

	hub, e, err := s.enrolled(ctx, r.PostFormValue("id"))
	if err != nil {
		s.fail(w, entry{Action: action}, err)
		return
	}

	if e.State != hubadmin.EnrollAccepted {
		s.fail(w, entry{Action: action, Station: e.Name}, errors.New("the station is not accepted"))
		return
	}

	cert, err := s.dir.CertifyStation(e.Name, e.Identity, e.Fingerprint, trusted)
	if err != nil {
		s.fail(w, entry{Action: action, Station: e.Name}, err)
		return
	}

	if certErr := hub.CertifyStation(ctx, e.ID, cert); certErr != nil {
		s.hubConn.forget(certErr)
		s.fail(w, entry{Action: action, Station: e.Name}, certErr)

		return
	}

	s.record(w, entry{Action: action, Station: e.Name})

	reg, err := s.dir.Registry()
	if err != nil {
		s.part(w, "error", err.Error())
		return
	}

	what := "is no longer trusted with the players' Steam sign-in"
	if trusted {
		what = "is trusted with the players' Steam sign-in from their next session"
	}

	s.stationNote(w, r, reg, e.Name, what)
}

// ban bans a station that came from an account page: the hub never lets it in again and drops
// it at once; an accepted one also leaves the register and the VPS.
func (s *Server) ban(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout+vpsTimeout)
	defer cancel()

	hub, e, err := s.enrolled(ctx, r.PostFormValue("id"))
	if err != nil {
		s.fail(w, entry{Action: "ban"}, err)
		return
	}

	var peer *peerResult

	if e.State == hubadmin.EnrollAccepted {
		if err := s.dir.Revoke(e.Name); err != nil {
			s.part(w, "error", err.Error())
		}

		p := s.peer(ctx, e.Name, "remove")
		peer = &p
	}

	if err := hub.BanStation(ctx, e.ID); err != nil {
		s.hubConn.forget(err)
		s.fail(w, entry{Action: "ban", Station: e.Name}, err)

		return
	}

	s.record(w, entry{Action: "ban", Station: e.Name})

	if peer != nil && !peer.Done {
		s.part(w, "peer", *peer)
		s.part(w, "error", e.Name+" is banned in the hub, which no longer lets it register, but its peer is still on the VPS: remove it.")

		return
	}

	if peer == nil {
		s.stationsDone(w, r, "banned", e.Name, peerResult{Name: e.Name, Action: "remove", Done: true})
		return
	}

	s.stationsDone(w, r, "banned", e.Name, *peer)
}

// forgetAction is the journal's name of removing a revoked station.
const forgetAction = "forget"

// forget removes a revoked station from the register and, for one from the account pages, its
// banned record in the hub. One the hub still has connected stays: its peer is on the VPS.
func (s *Server) forget(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	name := r.PostFormValue("name")

	err := s.forgetStation(ctx, name, r.PostFormValue("id"))
	if err != nil {
		s.fail(w, entry{Action: forgetAction, Station: name}, err)
		return
	}

	s.record(w, entry{Action: forgetAction, Station: name})

	reg, err := s.dir.Registry()
	if err != nil {
		s.part(w, "error", err.Error())
		return
	}

	s.stationNote(w, r, reg, name, "is removed from the register")
}

// forgetStation checks the station is revoked and not connected, removes the hub's record of id,
// if any, then the register's entry.
func (s *Server) forgetStation(ctx context.Context, name, id string) error {
	reg, err := s.dir.Registry()
	if err != nil {
		return err
	}

	i := slices.IndexFunc(reg.Stations, func(st registry.Station) bool { return st.Name == name && st.Revoked })
	if i < 0 {
		return fmt.Errorf("no revoked station named %q is in the register", name)
	}

	live, _, err := s.liveStations(ctx)
	if err != nil && !errors.Is(err, ownerdir.ErrNoVPS) {
		return err
	}

	if slices.ContainsFunc(live, func(l hubadmin.LiveStation) bool { return l.Address == reg.Stations[i].Address && l.Connected }) {
		return errors.New("it is still connected: remove its peer on the VPS first")
	}

	if id != "" {
		hub, hubErr := s.hub(ctx)
		if hubErr != nil {
			return hubErr
		}

		// A record already gone is what removing wants.
		if hubErr = hub.ForgetStation(ctx, id); status.Code(hubErr) != codes.NotFound && hubErr != nil {
			s.hubConn.forget(hubErr)
			return hubErr
		}
	}

	return s.dir.Forget(name)
}

// stationNote says what happened to the station, with no peer to show, and puts the fresh
// table in place.
func (s *Server) stationNote(w http.ResponseWriter, r *http.Request, reg registry.Registry, name, what string) {
	s.part(w, "station-trust", map[string]any{"What": what, "Name": name, "View": s.stationsView(r.Context(), reg)})
}

// stationsDone says what happened to the station and puts the fresh table in place.
func (s *Server) stationsDone(w http.ResponseWriter, r *http.Request, what, name string, peer peerResult) {
	reg, err := s.dir.Registry()
	if err != nil {
		s.part(w, "error", err.Error())
		return
	}

	s.part(w, "station-done", map[string]any{"What": what, "Name": name, "Peer": peer, "View": s.stationsView(r.Context(), reg)})
}

// journalPageSize is how many entries one page of the journal shows.
const journalPageSize = 50

// journalPage shows one page of the journal, the newest first; ?page=2 is the one before.
func (s *Server) journalPage(w http.ResponseWriter, r *http.Request) {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	entries, err := s.journal.last(math.MaxInt)

	pages := max((len(entries)+journalPageSize-1)/journalPageSize, 1)
	page = min(page, pages)
	from := (page - 1) * journalPageSize

	data := map[string]any{
		"Entries": entries[from:min(from+journalPageSize, len(entries))],
		"Total":   len(entries), "Page": page, "Pages": pages,
	}
	if page > 1 {
		data["Newer"] = page - 1
	}

	if page < pages {
		data["Older"] = page + 1
	}

	if err != nil {
		data["Error"] = err.Error()
	}

	s.show(w, "journal", data)
}

// download gives back a file the panel made.
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		http.NotFound(w, r)
		return
	}

	f, err := os.Open(filepath.Join(s.dir.Path(), outDir, name)) //nolint:gosec // owner/peer config path, not external input
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, name, info.ModTime(), f)
}
