package panel

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/hubadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
)

// reportPart is the station and id of a report as the hub names it (hub_admin.proto).
var (
	reportStation = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	reportID      = regexp.MustCompile(`^\d{13}-[A-Za-z0-9_-]{1,64}$`)
)

// hubData asks the hub through ask and fills data with what went wrong, if anything; it gives the
// register's names of the hub's stations.
func (s *Server) hubData(r *http.Request, data map[string]any, ask func(context.Context, hubClient) error) map[string]string {
	ctx, cancel := context.WithTimeout(r.Context(), hubTimeout)
	defer cancel()

	hub, err := s.hub(ctx)

	var live []hubadmin.LiveStation

	if err == nil {
		if err = ask(ctx, hub); err == nil {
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

	return stationNames
}

// reportsPage lists the stations' reports of failed sessions.
func (s *Server) reportsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}

	var list []hubadmin.SessionReport

	names := s.hubData(r, data, func(ctx context.Context, hub hubClient) (err error) {
		list, err = hub.SessionReports(ctx)
		return err
	})

	data["Reports"], data["Names"] = list, names
	s.show(w, "reports", data)
}

// reportPage shows one report with the ends of its logs.
func (s *Server) reportPage(w http.ResponseWriter, r *http.Request) {
	station, id := r.PathValue("station"), r.PathValue("id")
	if !reportStation.MatchString(station) || !reportID.MatchString(id) {
		http.NotFound(w, r)
		return
	}

	data := map[string]any{}

	var report hubadmin.SessionReport

	names := s.hubData(r, data, func(ctx context.Context, hub hubClient) (err error) {
		report, err = hub.SessionReport(ctx, station+"/"+id)
		return err
	})

	data["Report"], data["Names"] = report, names
	s.show(w, "report", data)
}
