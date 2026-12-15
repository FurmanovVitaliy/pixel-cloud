package panel

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/configedit"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
)

// restartWait bounds a restart: docker gives a container 20 s to stop, then starts it again.
const restartWait = 90 * time.Second

// hostRates are what the VPS did between two readings: CPU busy and bytes a second.
type hostRates struct {
	CPU float64
	// Net holds an interface's receive and send rates, by name.
	Net map[string][2]float64
}

// rates compares the reading with the one before; the first reading has none.
// o is updated in place with each container's CPU percent when a previous reading has one.
func (s *Server) rates(o *overview.Overview) (hostRates, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev := s.lastOverview
	s.lastOverview = o
	overview.ContainerCPU(prev, o)

	if prev == nil {
		return hostRates{}, false
	}

	secs := o.At.Sub(prev.At).Seconds()
	if secs <= 0 || o.Host.CPUTotal <= prev.Host.CPUTotal {
		return hostRates{}, false
	}

	total := float64(o.Host.CPUTotal - prev.Host.CPUTotal)
	idle := float64(o.Host.CPUIdle - prev.Host.CPUIdle)
	r := hostRates{CPU: 100 * (total - idle) / total, Net: map[string][2]float64{}}

	for _, n := range o.Host.Net {
		for _, p := range prev.Host.Net {
			if p.Name == n.Name && n.RX >= p.RX && n.TX >= p.TX {
				r.Net[n.Name] = [2]float64{float64(n.RX-p.RX) / secs, float64(n.TX-p.TX) / secs}
			}
		}
	}

	return r, true
}

func (s *Server) servicesView(ctx context.Context) map[string]any {
	data := map[string]any{}

	o, err := s.overview(ctx)
	if err == nil {
		if r, ok := s.rates(&o); ok {
			data["Rates"] = r
		}

		data["Overview"] = o

		running, errs := 0, 0

		for i := range o.Containers {
			if o.Containers[i].Running() {
				running++
			}

			errs += max(o.Containers[i].Errors, 0)
		}

		data["Running"], data["Errors"] = running, errs
	}

	pageError(data, err)

	configs := map[string]bool{}
	for _, service := range configedit.Services() {
		configs[service] = true
	}

	data["Configs"] = configs

	return data
}

func (s *Server) overview(ctx context.Context) (overview.Overview, error) {
	sh, err := s.shell()
	if err != nil {
		return overview.Overview{}, err
	}

	localCtx, cancel := context.WithTimeout(ctx, vpsTimeout)
	defer cancel()

	return vps.ServicesOverview(localCtx, sh)
}

func (s *Server) servicesPage(w http.ResponseWriter, r *http.Request) {
	s.show(w, "services", s.servicesView(r.Context()))
}

// restartService restarts one of the VPS's services.
func (s *Server) restartService(w http.ResponseWriter, r *http.Request) {
	service := r.PostFormValue("service")
	if !slices.Contains(overview.Services(), service) {
		s.part(w, "error", "no such service")
		return
	}

	if err := s.restart(r.Context(), service); err != nil {
		s.fail(w, entry{Action: "restart " + service}, err)
		return
	}

	s.record(w, entry{Action: "restart " + service})
	s.part(w, "saved", service+" restarted.")
}

func (s *Server) restart(ctx context.Context, service string) error {
	sh, err := s.shell()
	if err != nil {
		return err
	}

	localCtx, cancel := context.WithTimeout(ctx, restartWait)
	defer cancel()

	return vps.RestartService(localCtx, sh, service)
}

func (s *Server) readConfig(ctx context.Context, service string) (configedit.Config, error) {
	sh, err := s.shell()
	if err != nil {
		return configedit.Config{}, err
	}

	localCtx, cancel := context.WithTimeout(ctx, vpsTimeout)
	defer cancel()

	return vps.ReadConfig(localCtx, sh, service)
}

func (s *Server) configPage(w http.ResponseWriter, r *http.Request) {
	service := r.PathValue("service")
	if _, ok := configedit.File(service); !ok {
		http.NotFound(w, r)
		return
	}

	data := map[string]any{"Service": service}

	cfg, err := s.readConfig(r.Context(), service)
	if err == nil {
		data["Config"] = cfg
	}

	pageError(data, err)
	s.show(w, "config", data)
}

// saveConfig writes the owner's edit and, when asked, restarts the service; the editor then
// holds the file as it is now.
func (s *Server) saveConfig(w http.ResponseWriter, r *http.Request) {
	service := r.PostFormValue("service")
	if _, ok := configedit.File(service); !ok {
		s.part(w, "error", "no such configuration")
		return
	}

	sh, err := s.shell()
	if err != nil {
		s.fail(w, entry{Action: "config " + service}, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), vpsTimeout)
	defer cancel()

	written, err := vps.WriteConfig(ctx, sh, service, r.PostFormValue("sum"), r.PostFormValue("text"))
	if err != nil {
		s.fail(w, entry{Action: "config " + service}, err)
		return
	}

	changed := written.Changed
	said := "Nothing changed in the configuration of " + service + "."

	if changed {
		s.record(w, entry{Action: "config " + service})
		said = "The configuration of " + service + " is saved: it takes effect when " + service + " restarts."
	}

	if r.PostFormValue("restart") != "" {
		if err = s.restart(r.Context(), service); err != nil {
			s.fail(w, entry{Action: "restart " + service}, err)
			return
		}

		s.record(w, entry{Action: "restart " + service})

		said = service + " restarted; its configuration did not change."
		if changed {
			said = service + " restarted on the saved configuration."
		}
	}

	if written.NewMode != "" {
		said += " " + s.publishForMode(written.NewMode)
	}

	cfg, err := s.readConfig(r.Context(), service)
	if err != nil {
		s.part(w, "error", "saved, but the file did not read again: "+err.Error())
		return
	}

	s.part(w, "config-saved", map[string]any{"Said": said, "Config": cfg})
}

// publishForMode starts publishing the session image of the hub's new mode: a station holds
// only the image of one mode, and without it every launch of the other fails. It
// says what it did for the owner.
func (s *Server) publishForMode(mode string) string {
	if err := s.startPublish("session"); err != nil {
		return "The hub's mode is now " + mode + ", but the session image of that mode is not being published (" +
			err.Error() + "): publish it from Publish, or no game starts."
	}

	return "The hub's mode is now " + mode + ": the session image of that mode is being published (see Publish); " +
		"the stations take it within an hour."
}
