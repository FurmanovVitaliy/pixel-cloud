package telemetry

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
)

// Without an export the service still makes trace ids, and sends nothing.
//
//nolint:paralleltest // Setup installs global providers
func TestSetup_WithoutExportMakesTraceIDs(t *testing.T) {
	for _, v := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		t.Setenv(v, "")
	}

	require.False(t, Exporting())

	shutdown, err := Setup(context.Background(), "test-service", "0.0.0")
	require.NoError(t, err)

	defer func() { require.NoError(t, shutdown(context.Background())) }()

	_, span := otel.Tracer("test").Start(context.Background(), "call")
	defer span.End()

	assert.True(t, span.SpanContext().HasTraceID())
}

func TestExporting_TakesTheStandardVariables(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "http://collector:4317")

	assert.True(t, Exporting())
}
