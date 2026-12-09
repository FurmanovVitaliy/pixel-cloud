package panel

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/logs"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
)

// logQuery reads the logs form; what is missing takes the first choice.
func logQuery(r *http.Request) (q logs.Query, follow bool) {
	q = logs.Query{Service: overview.Services()[0], Lines: logs.LineCounts()[1]}

	if v := r.FormValue("service"); v != "" {
		q.Service = v
	}

	if v, err := strconv.Atoi(r.FormValue("lines")); err == nil {
		q.Lines = v
	}

	q.Errors = r.FormValue("errors") != ""
	q.Grep = strings.TrimSpace(r.FormValue("grep"))

	return q, r.FormValue("follow") != ""
}

func (s *Server) logsPage(w http.ResponseWriter, r *http.Request) {
	q, follow := logQuery(r)
	data := s.logsView(r.Context(), q, follow)
	data["Services"], data["Counts"] = overview.Services(), logs.LineCounts()
	s.show(w, "logs", data)
}

// logLines is the log block alone, for the form and for following.
func (s *Server) logLines(w http.ResponseWriter, r *http.Request) {
	q, follow := logQuery(r)
	s.part(w, "log-lines", s.logsView(r.Context(), q, follow))
}

func (s *Server) logsView(ctx context.Context, q logs.Query, follow bool) map[string]any {
	data := map[string]any{"Query": q, "Follow": follow}

	sh, err := s.shell()
	if err == nil {
		localCtx, cancel := context.WithTimeout(ctx, vpsTimeout)
		defer cancel()

		var lines []logs.Line
		if lines, err = vps.Logs(localCtx, sh, q); err == nil {
			data["Lines"] = lines
		}
	}

	pageError(data, err)

	return data
}
