package debug

import (
	"net/http"
)

// handleMonitoringCurrent returns current monitoring data.
func (s *Server) handleMonitoringCurrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Get current monitoring data (no context required)
	load := s.deps.MonitoringService.GetCurrentLoad()

	response := MonitoringCurrentResponse{
		CPU:     load.CPU,
		RAM:     load.RAM,
		GPU:     load.GPU,
		Network: load.NET,
	}

	respondJSON(w, http.StatusOK, response)
}
