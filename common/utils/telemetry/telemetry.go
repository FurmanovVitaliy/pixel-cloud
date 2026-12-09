// Package telemetry sets up OpenTelemetry for a service: traces and metrics, exported over OTLP
// only when the operator turns the export on with the standard OpenTelemetry environment
// (OTEL_EXPORTER_OTLP_ENDPOINT, or the _TRACES_ and _METRICS_ ones). Without it the service still
// makes trace ids, so its logs and errors carry them, and sends nothing anywhere.
//
// The gRPC servers and clients of common/utils/grpc and the router of common/utils/http record
// their calls through the providers Setup installs.
package telemetry

import (
	"context"
	"errors"
	"os"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// Shutdown flushes what is left to export and stops the providers.
type Shutdown func(ctx context.Context) error

// Setup installs the service's tracer and meter providers and the W3C propagation of trace context
// between services. Call the Shutdown it returns when the service stops.
func Setup(ctx context.Context, service, version string) (Shutdown, error) {
	res, err := resource.Merge(resource.Default(), resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceName(service), semconv.ServiceVersion(version)))
	if err != nil {
		return nil, err
	}

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))

	if !Exporting() {
		// Trace ids for the logs and errors, no spans sent.
		tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res))
		otel.SetTracerProvider(tp)

		return tp.Shutdown, nil
	}

	traces, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, err
	}

	metrics, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		return nil, errors.Join(err, traces.Shutdown(ctx))
	}

	tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res), sdktrace.WithBatcher(traces))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metrics)))

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)

	return func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx))
	}, nil
}

// Exporting says whether the operator turned the export on.
func Exporting() bool {
	for _, v := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		if os.Getenv(v) != "" {
			return true
		}
	}

	return false
}

// Within runs the shutdown with at most d for it, as a stopping service can spare.
func (s Shutdown) Within(d time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()

	return s(ctx)
}

// BuildVersion is the version Go recorded in the binary: its module's version, "(devel)" for a
// build of a working tree.
func BuildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}

	return "(devel)"
}
