package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/trace"
)

// The access log names the request, not the client: no address, no query.
func TestAccessLog_KeepsNoAddressOrQuery(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	handler := accessLog(slog.New(slog.NewJSONHandler(&logged, nil)))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/tv-login?code=ABCD-1234", http.NoBody)
	req.RemoteAddr = "198.51.100.23:40000"
	handler.ServeHTTP(httptest.NewRecorder(), req)

	line := logged.String()
	assert.Contains(t, line, `"path":"/auth/tv-login"`)
	assert.Contains(t, line, `"status":418`)
	assert.NotContains(t, line, "ABCD-1234")
	assert.NotContains(t, line, "198.51.100.23")
}

// A traced request names its trace, so its line can be found from the trace.
func TestAccessLog_NamesTheTrace(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	handler := accessLog(slog.New(slog.NewJSONHandler(&logged, nil)))(http.NotFoundHandler())

	traceID := trace.TraceID{1, 2, 3}
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: trace.SpanID{1}}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/games", http.NoBody))

	assert.Contains(t, logged.String(), `"trace_id":"`+traceID.String()+`"`)
}
