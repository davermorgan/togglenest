// Package telemetry sets up OpenTelemetry for a Go service: traces, metrics
// and logs, exported over OTLP (ADR 0010). It holds no domain logic: each
// service names its own spans, metrics and attributes, following
// docs/development/observability.md.
//
// Everything is configured with the standard OTEL_* environment variables.
// With no OTLP endpoint set nothing is exported, but spans are still made,
// so log lines carry trace and span IDs that tie a request's lines together.
package telemetry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Scope is the instrumentation scope of the spans and metrics this package
// makes itself, such as MongoDB commands.
const Scope = "github.com/davermorgan/togglenest/libs/go/telemetry"

// Options are what Setup needs beyond the environment.
type Options struct {
	// Service is the service's name, used unless OTEL_SERVICE_NAME is set.
	Service string
	// Level is the lowest level logged. Default Info.
	Level slog.Leveler
	// Stdout is where log lines are written as JSON. Default os.Stdout.
	Stdout io.Writer
}

// Telemetry is a service's telemetry, set up. Call Shutdown before exiting.
type Telemetry struct {
	// Logger writes JSON to stdout, and sends to OpenTelemetry when logs are
	// exported. Use its Context methods, so lines carry the trace.
	Logger *slog.Logger

	flush    []func(context.Context) error
	shutdown []func(context.Context) error
}

// Setup sets up the global tracer and meter providers and the W3C trace
// context propagator, and returns the service's logger.
//
// Each signal is exported over OTLP (HTTP) when OTEL_EXPORTER_OTLP_ENDPOINT,
// or that signal's own endpoint, is set, and not when OTEL_SDK_DISABLED is
// true. The exporters read the rest of their settings, such as headers,
// from the environment themselves.
func Setup(ctx context.Context, o Options) (*Telemetry, error) {
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Level == nil {
		o.Level = slog.LevelInfo
	}

	// Attributes from OTEL_RESOURCE_ATTRIBUTES and OTEL_SERVICE_NAME win.
	// Each process is its own instance, so the counters of Lambda instances
	// running side by side aren't mixed up.
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", o.Service),
			attribute.String("service.instance.id", uuid.NewString()),
		),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, err
	}

	t := &Telemetry{}
	plain := NewLogger(o.Stdout, o.Level)
	// The SDK's own problems, such as an export that fails, go to stdout
	// only: sending them to OpenTelemetry could fail the same way.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		plain.Warn("telemetry", "error", err)
	}))
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))

	// Traces: always made, so logs carry IDs; exported when configured.
	traceOpts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if exporting(os.Getenv, "TRACES") {
		exp, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, err
		}
		traceOpts = append(traceOpts, sdktrace.WithBatcher(exp))
	}
	tp := sdktrace.NewTracerProvider(traceOpts...)
	otel.SetTracerProvider(tp)
	t.add(tp.ForceFlush, tp.Shutdown)

	if exporting(os.Getenv, "METRICS") {
		exp, err := otlpmetrichttp.New(ctx)
		if err != nil {
			return nil, t.fail(ctx, err)
		}
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp)))
		otel.SetMeterProvider(mp)
		t.add(mp.ForceFlush, mp.Shutdown)
	}

	t.Logger = plain
	if exporting(os.Getenv, "LOGS") {
		exp, err := otlploghttp.New(ctx)
		if err != nil {
			return nil, t.fail(ctx, err)
		}
		lp := sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)))
		t.add(lp.ForceFlush, lp.Shutdown)
		t.Logger = slog.New(newHandler(o.Level,
			slog.NewJSONHandler(o.Stdout, &slog.HandlerOptions{Level: o.Level}),
			otelslog.NewHandler(o.Service, otelslog.WithLoggerProvider(lp)),
		))
	}
	return t, nil
}

// Exporting is whether any telemetry is sent anywhere.
func Exporting(getenv func(string) string) bool {
	return exporting(getenv, "TRACES") || exporting(getenv, "METRICS") || exporting(getenv, "LOGS")
}

// exporting reports whether a signal (TRACES, METRICS or LOGS) is exported.
func exporting(getenv func(string) string, signal string) bool {
	if getenv("OTEL_SDK_DISABLED") == "true" {
		return false
	}
	return getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" || getenv("OTEL_EXPORTER_OTLP_"+signal+"_ENDPOINT") != ""
}

func (t *Telemetry) add(flush, shutdown func(context.Context) error) {
	t.flush = append(t.flush, flush)
	t.shutdown = append(t.shutdown, shutdown)
}

func (t *Telemetry) fail(ctx context.Context, err error) error {
	return errors.Join(err, t.Shutdown(ctx))
}

// Flush sends everything recorded so far. On Lambda, call it before each
// invocation returns: the function may be frozen straight after.
func (t *Telemetry) Flush(ctx context.Context) error {
	var errs []error
	for _, f := range t.flush {
		errs = append(errs, f(ctx))
	}
	return errors.Join(errs...)
}

// Shutdown flushes and stops exporting.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	var errs []error
	for i := len(t.shutdown) - 1; i >= 0; i-- {
		errs = append(errs, t.shutdown[i](ctx))
	}
	return errors.Join(errs...)
}

// FlushAfter wraps a Lambda handler so telemetry is flushed after each
// invocation, before Lambda can freeze the function.
func FlushAfter[E, R any](t *Telemetry, h func(context.Context, E) (R, error)) func(context.Context, E) (R, error) {
	return func(ctx context.Context, e E) (R, error) {
		defer func() { _ = t.Flush(context.WithoutCancel(ctx)) }()
		return h(ctx, e)
	}
}
