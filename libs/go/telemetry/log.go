package telemetry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// NewLogger returns a logger that writes JSON lines to w, the way Setup's
// does: with the attributes from With and, for lines logged with a context
// that has a span, its trace_id and span_id. A nil level is Info. Tests
// use it to see what's logged.
func NewLogger(w io.Writer, level slog.Leveler) *slog.Logger {
	if level == nil {
		level = slog.LevelInfo
	}
	return slog.New(newHandler(level, slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}), nil))
}

// Redacted replaces the value of an attribute that must never be logged.
const Redacted = "[redacted]"

// sensitive are words that, in an attribute's key, mean its value must not
// be recorded: docs/development/observability.md lists what's never
// recorded. A backstop: the rule is not to log these in the first place.
var sensitive = []string{"authorization", "body", "cookie", "email", "password", "secret", "token"}

func isSensitive(key string) bool {
	k := strings.ToLower(key)
	for _, s := range sensitive {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

func redact(a slog.Attr) slog.Attr {
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		out := make([]slog.Attr, len(attrs))
		for i, g := range attrs {
			out[i] = redact(g)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(out...)}
	}
	if isSensitive(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	return a
}

// handler sends each record to stdout as JSON with its trace's IDs, and to
// OpenTelemetry (which takes the trace from the context itself) when
// logs are exported. Both get the attributes from With, with sensitive ones
// redacted.
type handler struct {
	level slog.Leveler
	json  slog.Handler
	otel  slog.Handler // nil when logs aren't exported
}

func newHandler(level slog.Leveler, json, otel slog.Handler) *handler {
	return &handler{level: level, json: json, otel: otel}
}

func (h *handler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.level.Level()
}

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redact(a))
		return true
	})
	for _, kv := range fromContext(ctx) {
		out.AddAttrs(redact(toSlog(kv)))
	}

	var errs []error
	if h.otel != nil {
		errs = append(errs, h.otel.Handle(ctx, out.Clone()))
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		out.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	errs = append(errs, h.json.Handle(ctx, out))
	return errors.Join(errs...)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	safe := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		safe[i] = redact(a)
	}
	n := *h
	n.json = h.json.WithAttrs(safe)
	if h.otel != nil {
		n.otel = h.otel.WithAttrs(safe)
	}
	return &n
}

func (h *handler) WithGroup(name string) slog.Handler {
	n := *h
	n.json = h.json.WithGroup(name)
	if h.otel != nil {
		n.otel = h.otel.WithGroup(name)
	}
	return &n
}

type attrsKey struct{}

// With adds attributes to the span in ctx, and returns a context whose log
// lines carry them too. Use it for the IDs a request is about, such as the
// caller's (UserID) or a flag's, so every line and span can be found by
// them.
func With(ctx context.Context, attrs ...attribute.KeyValue) context.Context {
	trace.SpanFromContext(ctx).SetAttributes(attrs...)
	prev := fromContext(ctx)
	return context.WithValue(ctx, attrsKey{}, append(slices.Clip(prev), attrs...))
}

func fromContext(ctx context.Context) []attribute.KeyValue {
	attrs, _ := ctx.Value(attrsKey{}).([]attribute.KeyValue)
	return attrs
}

func toSlog(kv attribute.KeyValue) slog.Attr {
	k := string(kv.Key)
	switch kv.Value.Type() {
	case attribute.BOOL:
		return slog.Bool(k, kv.Value.AsBool())
	case attribute.INT64:
		return slog.Int64(k, kv.Value.AsInt64())
	case attribute.FLOAT64:
		return slog.Float64(k, kv.Value.AsFloat64())
	case attribute.STRING:
		return slog.String(k, kv.Value.AsString())
	default:
		return slog.String(k, kv.Value.Emit())
	}
}
