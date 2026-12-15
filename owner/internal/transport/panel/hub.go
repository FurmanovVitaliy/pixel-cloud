package panel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/hubadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// hubTimeout bounds what the panel waits for the hub, an SSH forward's start included.
const hubTimeout = 20 * time.Second

// hubClient is what the panel asks of the hub's admin API.
type hubClient interface {
	Stations(ctx context.Context) ([]hubadmin.LiveStation, error)
	PlaySessions(ctx context.Context) ([]hubadmin.PlaySession, error)
	StopPlaySession(ctx context.Context, id string) error
	DeleteSaves(ctx context.Context, playerID int64) error
	SavesVersions(ctx context.Context, playerID int64) ([]hubadmin.SavesVersion, error)
	RestoreSaves(ctx context.Context, playerID, version int64) (int64, error)
	Enrolled(ctx context.Context) ([]hubadmin.Enrolled, error)
	AcceptStation(ctx context.Context, id string, a ownerdir.Admission) error
	BanStation(ctx context.Context, id string) error
	ForgetStation(ctx context.Context, id string) error
	CertifyStation(ctx context.Context, id string, cert []byte) error
	SessionReports(ctx context.Context) ([]hubadmin.SessionReport, error)
	SessionReport(ctx context.Context, id string) (hubadmin.SessionReport, error)
}

// connCache keeps one connection to an admin API while it lives.
type connCache[C interface {
	Alive() bool
	Close() error
}] struct {
	dial func(context.Context) (C, error)
	mu   sync.Mutex
	conn C
	has  bool
}

func (c *connCache[C]) get(ctx context.Context) (C, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.has && c.conn.Alive() {
		return c.conn, nil
	}

	if c.has {
		_ = c.conn.Close()
		c.has = false
	}

	conn, err := c.dial(ctx)
	if err != nil {
		return conn, err
	}

	c.conn, c.has = conn, true

	return conn, nil
}

// forget drops the connection after a call that failed on the way: the next one connects
// again. An answer of the service, such as no such user, keeps it for the other requests.
func (c *connCache[C]) forget(err error) {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Unknown:
	default:
		return
	}

	c.close()
}

func (c *connCache[C]) close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.has {
		_ = c.conn.Close()
		c.has = false
	}
}

// stationRow is a station of the owner's register with what the hub knows of it.
type stationRow struct {
	registry.Station
	// Live is the hub's entry for the address, a connected one if there is one.
	Live *hubadmin.LiveStation
	// Others are the hub's other entries for the address: names the station had before it
	// came back, kept by the hub for a few minutes.
	Others []hubadmin.LiveStation
	// Enrolled is how the station came from an account page; nil for one issued by a ticket (the older flow).
	Enrolled *hubadmin.Enrolled
	// Trusted is the owner's word in the hub's certificate of an accepted station;
	// TrustError says why the certificate was not taken.
	Trusted    bool
	TrustError string
}

// State is the row's place in the filter: revoked, connected, or down (accepted, not connected).
func (r stationRow) State() string {
	switch {
	case r.Revoked:
		return "revoked"
	case r.Live != nil && r.Live.Connected:
		return "connected"
	default:
		return "down"
	}
}

// stationsView is the register joined with the hub's live stations by tunnel address.
type stationsView struct {
	Reg  registry.Registry
	Rows []stationRow
	// Strangers are stations the hub has that the register does not know.
	Strangers []hubadmin.LiveStation
	// Waiting are the stations that spent an install code and wait for the owner.
	Waiting  []hubadmin.Enrolled
	NoVPS    bool
	HubError string
}

// stationPulse is the register as the page shows it. It is derived for the screen and stored nowhere.
type stationPulse struct {
	Register  int
	Connected int
	Down      int
	Revoked   int
	Waiting   int
	Strangers int
	Games     uint32
	FreeSlots uint32
}

// Pulse counts the rows already joined for the page.
func (v stationsView) Pulse() stationPulse {
	p := stationPulse{
		Register:  len(v.Rows),
		Waiting:   len(v.Waiting),
		Strangers: len(v.Strangers),
	}

	for i := range v.Rows {
		switch v.Rows[i].State() {
		case "revoked":
			p.Revoked++
		case "connected":
			p.Connected++
			p.Games += v.Rows[i].Live.Games
			p.FreeSlots += v.Rows[i].Live.PlayerSlots
		default:
			p.Down++
		}
	}

	return p
}

// liveStations asks the hub for its stations and the ones that came from the account pages;
// without it the page shows the register alone.
func (s *Server) liveStations(ctx context.Context) ([]hubadmin.LiveStation, []hubadmin.Enrolled, error) {
	ctx, cancel := context.WithTimeout(ctx, hubTimeout)
	defer cancel()

	hub, err := s.hub(ctx)
	if err != nil {
		return nil, nil, err
	}

	live, err := hub.Stations(ctx)
	if err != nil {
		s.hubConn.forget(err)
		return nil, nil, err
	}

	enrolled, err := hub.Enrolled(ctx)
	if err != nil {
		s.hubConn.forget(err)
	}

	return live, enrolled, err
}

func (s *Server) stationsView(ctx context.Context, reg registry.Registry) stationsView { //nolint:gocyclo // view assembles the station table field by field
	view := stationsView{Reg: reg}

	live, enrolled, err := s.liveStations(ctx)
	switch {
	case errors.Is(err, ownerdir.ErrNoVPS):
		view.NoVPS = true
	case err != nil:
		view.HubError = err.Error()
	}

	byAddress := map[string][]hubadmin.LiveStation{}
	for _, l := range live {
		byAddress[l.Address] = append(byAddress[l.Address], l)
	}

	byKey := map[string]hubadmin.Enrolled{}

	for i := range enrolled {
		switch enrolled[i].State {
		case hubadmin.EnrollPending:
			view.Waiting = append(view.Waiting, enrolled[i])
		default:
			byKey[enrolled[i].WireGuard] = enrolled[i]
		}
	}

	known := map[string]bool{}

	for _, st := range reg.Stations {
		row := stationRow{Station: st}
		if e, ok := byKey[st.WireGuard]; ok {
			row.Enrolled = &e

			if e.State == hubadmin.EnrollAccepted {
				trusted, trustErr := s.dir.StationTrusted(e.StationCert, e.Name, e.Identity, e.Fingerprint)
				row.Trusted = trusted

				if trustErr != nil {
					row.TrustError = trustErr.Error()
				}
			}
		}

		if entries := byAddress[st.Address]; len(entries) > 0 && !known[st.Address] {
			// A station back after a break has a new name; the old entry stays a while.
			chosen := 0

			for i, l := range entries {
				if l.Connected {
					chosen = i
					break
				}
			}

			l := entries[chosen]
			row.Live = &l

			for i, other := range entries {
				if i != chosen {
					row.Others = append(row.Others, other)
				}
			}
		}

		known[st.Address] = true

		view.Rows = append(view.Rows, row)
	}

	for _, l := range live {
		if !known[l.Address] {
			view.Strangers = append(view.Strangers, l)
		}
	}

	return view
}

// sessionsPage lists the open play sessions with the register's names of their stations.
func (s *Server) sessionsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}

	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	hub, err := s.hub(ctx)

	var (
		sessions []hubadmin.PlaySession
		live     []hubadmin.LiveStation
	)

	if err == nil {
		if sessions, err = hub.PlaySessions(ctx); err == nil {
			live, err = hub.Stations(ctx)
		}

		if err != nil {
			s.hubConn.forget(err)
		}
	}

	switch {
	case errors.Is(err, ownerdir.ErrNoVPS):
		data["NoVPS"] = true
	case err != nil:
		data["HubError"] = err.Error()
	}

	names := map[string]string{}

	if reg, regErr := s.dir.Registry(); regErr == nil {
		for _, st := range reg.Stations {
			if !st.Revoked {
				names[st.Address] = st.Name
			}
		}
	}

	stationNames := map[string]string{}

	for _, l := range live {
		if name, ok := names[l.Address]; ok {
			stationNames[l.Name] = name
		}
	}

	type row struct {
		hubadmin.PlaySession
		StationName string
	}

	var rows []row
	for _, ps := range sessions {
		rows = append(rows, row{PlaySession: ps, StationName: stationNames[ps.Station]})
	}

	data["Sessions"] = rows
	s.show(w, "sessions", data)
}

// stopSession stops a play session as a blocked player's is: the station saves the player's
// data and the session closes.
func (s *Server) stopSession(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	if !sessionID.MatchString(id) {
		s.part(w, "error", "no such play session")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	hub, err := s.hub(ctx)
	if err == nil {
		if err = hub.StopPlaySession(ctx, id); err != nil {
			s.hubConn.forget(err)
		}
	}

	if err != nil {
		s.fail(w, entry{Action: "stop-session", File: id}, err)
		return
	}

	s.record(w, entry{Action: "stop-session", File: id})
	s.part(w, "saved", "The play session is stopped; the station keeps the player's data.")
}

// savesPage lists the copies of a player's data the hub keeps.
func (s *Server) savesPage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}

	data := map[string]any{"ID": id}

	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	hub, err := s.hub(ctx)
	if err == nil {
		var versions []hubadmin.SavesVersion
		if versions, err = hub.SavesVersions(ctx, id); err != nil {
			s.hubConn.forget(err)
		}

		data["Versions"] = versions
	}

	switch {
	case errors.Is(err, ownerdir.ErrNoVPS):
		data["NoVPS"] = true
	case err != nil:
		data["HubError"] = err.Error()
	}

	s.show(w, "saves", data)
}

// restoreSaves makes an older copy of a player's data the newest again: their next session
// starts from it.
func (s *Server) restoreSaves(w http.ResponseWriter, r *http.Request) {
	id, ok := formID(r)

	version, err := strconv.ParseInt(r.PostFormValue("version"), 10, 64)
	if !ok || err != nil || version <= 0 {
		s.part(w, "error", "no such copy")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	hub, err := s.hub(ctx)

	var restored int64
	if err == nil {
		if restored, err = hub.RestoreSaves(ctx, id, version); err != nil {
			s.hubConn.forget(err)
		}
	}

	e := entry{Action: "restore-saves", User: id, Version: int(version)}
	if err != nil {
		s.fail(w, e, err)
		return
	}

	s.record(w, e)
	s.part(w, "saved", fmt.Sprintf("The copy of %s is user #%d's newest again (version %d): their next game starts from it.",
		time.Unix(0, version).Local().Format("2006-01-02 15:04"), id, restored))
}
