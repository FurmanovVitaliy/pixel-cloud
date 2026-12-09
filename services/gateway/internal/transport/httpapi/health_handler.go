package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// readyTimeout bounds the health check of each service the gateway calls.
const readyTimeout = 2 * time.Second

// Healthz says the gateway's process is alive: an orchestrator restarts it when this fails.
func (h *handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

// Readyz says the gateway can serve: every service it calls answers SERVING to grpc.health.v1.
// An orchestrator sends it no traffic while this fails. The answer names the services that are not
// ready, nothing of why: the reason is in their own logs.
func (h *handler) Readyz(w http.ResponseWriter, r *http.Request) {
	var notReady []string

	for name, client := range h.ready {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		res, err := client.Check(ctx, &healthpb.HealthCheckRequest{})

		cancel()

		if err != nil || res.GetStatus() != healthpb.HealthCheckResponse_SERVING {
			notReady = append(notReady, name)
		}
	}

	sort.Strings(notReady)

	w.Header().Set("Content-Type", "application/json")

	if len(notReady) > 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
	}

	_ = json.NewEncoder(w).Encode(map[string]any{"ready": len(notReady) == 0, "not_ready": notReady})
}
