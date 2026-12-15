package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/libs/go/telemetry/telemetrytest"
)

// lines parses JSON log lines.
func lines(t *testing.T, b *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func TestSetupWithoutAnEndpointExportsNothingButLogsCarryTheTrace(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	var out bytes.Buffer
	tel, err := telemetry.Setup(context.Background(), telemetry.Options{Service: "test", Stdout: &out})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Shutdown(context.Background()) }()

	ctx, span := otel.Tracer("test").Start(context.Background(), "work")
	tel.Logger.InfoContext(ctx, "done", "count", 3)
	tel.Logger.DebugContext(ctx, "not logged at info")
	span.End()

	got := lines(t, &out)
	if len(got) != 1 {
		t.Fatalf("lines = %v", got)
	}
	if got[0]["trace_id"] != span.SpanContext().TraceID().String() || got[0]["span_id"] != span.SpanContext().SpanID().String() {
		t.Errorf("line = %v, want the span's IDs", got[0])
	}
	if err := tel.Flush(context.Background()); err != nil {
		t.Error(err)
	}
}

// collector stands in for an OTLP endpoint and records the paths posted to.
type collector struct {
	mu    sync.Mutex
	paths map[string]int
}

func (c *collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	c.mu.Lock()
	c.paths[r.URL.Path]++
	c.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
}

func (c *collector) got(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paths[path]
}

func TestSetupWithAnEndpointExportsEverySignal(t *testing.T) {
	c := &collector{paths: map[string]int{}}
	srv := httptest.NewServer(c)
	defer srv.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=test")

	var out bytes.Buffer
	tel, err := telemetry.Setup(context.Background(), telemetry.Options{Service: "test", Level: slog.LevelDebug, Stdout: &out})
	if err != nil {
		t.Fatal(err)
	}
	ctx, span := otel.Tracer("test").Start(context.Background(), "work")
	counter, _ := otel.Meter("test").Int64Counter("togglenest.test.things")
	counter.Add(ctx, 1)
	tel.Logger.DebugContext(ctx, "did a thing")
	span.End()

	if err := tel.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		if c.got(p) == 0 {
			t.Errorf("nothing posted to %s", p)
		}
	}
	if len(lines(t, &out)) != 1 {
		t.Errorf("stdout = %q, want the line there too", out.String())
	}
	if err := tel.Shutdown(context.Background()); err != nil {
		t.Error(err)
	}
}

func TestSetupHonoursSDKDisabled(t *testing.T) {
	c := &collector{paths: map[string]int{}}
	srv := httptest.NewServer(c)
	defer srv.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	t.Setenv("OTEL_SDK_DISABLED", "true")

	tel, err := telemetry.Setup(context.Background(), telemetry.Options{Service: "test", Stdout: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(context.Background(), "work")
	span.End()
	_ = tel.Shutdown(context.Background())
	if c.got("/v1/traces") != 0 {
		t.Error("exported although disabled")
	}
}

func TestLoggerRedactsAndCarriesContextAttributes(t *testing.T) {
	var out bytes.Buffer
	log := telemetry.NewLogger(&out, slog.LevelInfo).With("authToken", "abc", "service", "flags").WithGroup("req")
	ctx := telemetry.With(context.Background(),
		telemetry.UserID.String("u1"),
		attribute.Int64("n", 2), attribute.Bool("ok", true), attribute.Float64("f", 1.5),
		attribute.StringSlice("tags", []string{"a"}),
	)
	log.InfoContext(ctx, "signed in", "email", "someone@example.com", slog.Group("headers", "Authorization", "Bearer x", "accept", "json"))

	got := lines(t, &out)[0]
	if got["authToken"] != telemetry.Redacted || got["service"] != "flags" {
		t.Errorf("logger attrs = %v", got)
	}
	req, _ := got["req"].(map[string]any)
	if req["email"] != telemetry.Redacted {
		t.Errorf("email = %v, want redacted", req["email"])
	}
	headers, _ := req["headers"].(map[string]any)
	if headers["Authorization"] != telemetry.Redacted || headers["accept"] != "json" {
		t.Errorf("headers = %v", headers)
	}
	if req["user.id"] != "u1" || req["n"] != float64(2) || req["ok"] != true || req["f"] != 1.5 || req["tags"] != `["a"]` {
		t.Errorf("context attrs = %v", req)
	}
	if strings.Contains(out.String(), "someone@example.com") || strings.Contains(out.String(), "Bearer x") {
		t.Errorf("leaked: %s", out.String())
	}
}

func TestWithAddsToTheSpan(t *testing.T) {
	rec := telemetrytest.Start(t)
	ctx, span := otel.Tracer("test").Start(context.Background(), "work")
	ctx = telemetry.With(ctx, telemetry.UserID.String("u1"))
	ctx = telemetry.With(ctx, telemetry.RequestID.String("r1"))
	span.End()
	s, _ := rec.Span("work")
	if v, _ := telemetrytest.Attr(s, telemetry.UserID); v.AsString() != "u1" {
		t.Errorf("user.id = %v", v)
	}
	if v, ok := telemetrytest.Attr(s, "missing"); ok {
		t.Errorf("missing = %v", v)
	}
	_ = ctx
}

func TestMiddlewareTracesAndNamesTheOperation(t *testing.T) {
	rec := telemetrytest.Start(t)
	var log bytes.Buffer
	logger := telemetry.NewLogger(&log, slog.LevelInfo)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{id}", func(w http.ResponseWriter, r *http.Request) {
		telemetry.Operation(r.Context(), "GetThing", r.Pattern)
		logger.InfoContext(r.Context(), "got")
		w.WriteHeader(http.StatusTeapot)
	})
	mux.HandleFunc("POST /fail", func(w http.ResponseWriter, r *http.Request) {
		telemetry.Operation(r.Context(), "Fail", "")
		telemetry.Error(r.Context(), errors.New("boom"))
		w.WriteHeader(http.StatusInternalServerError)
	})
	h := telemetry.Middleware(mux)

	parent := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	req := httptest.NewRequest(http.MethodGet, "/things/7", nil)
	req.Header.Set("traceparent", "00-"+parent.TraceID().String()+"-"+parent.SpanID().String()+"-01")
	req.Header.Set(telemetry.RequestIDHeader, "req-1")
	h.ServeHTTP(httptest.NewRecorder(), req)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/fail", nil))

	s, ok := rec.Span("GetThing")
	if !ok {
		t.Fatalf("spans = %v", rec.SpanNames())
	}
	if s.SpanContext.TraceID() != parent.TraceID() || s.Parent.SpanID() != parent.SpanID() {
		t.Error("didn't continue the incoming trace")
	}
	if v, _ := telemetrytest.Attr(s, "http.route"); v.AsString() != "/things/{id}" {
		t.Errorf("http.route = %v", v)
	}
	if v, _ := telemetrytest.Attr(s, telemetry.RequestID); v.AsString() != "req-1" {
		t.Errorf("request ID = %v", v)
	}
	if l := lines(t, &log)[0]; l["trace_id"] != parent.TraceID().String() || l[string(telemetry.RequestID)] != "req-1" {
		t.Errorf("log line = %v", l)
	}
	if n := rec.Count(t, "http.server.request.duration", attribute.String("http.route", "/things/{id}")); n != 1 {
		t.Errorf("requests on the route = %d, want 1", n)
	}

	f, _ := rec.Span("Fail")
	if f.Status.Code != codes.Error || len(f.Events) == 0 {
		t.Errorf("failed span = %+v", f.Status)
	}
}

// The query can hold what someone searched for or filtered by, which is
// never recorded (observability.md): spans get no part of it, while the
// handler still gets all of it.
func TestMiddlewareKeepsTheQueryOffSpans(t *testing.T) {
	rec := telemetrytest.Start(t)
	var got, uri string
	h := telemetry.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		telemetry.Operation(r.Context(), "ListThings", "GET /things")
		got, uri = r.URL.Query().Get("q"), r.RequestURI
		w.WriteHeader(http.StatusOK)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/things?q=secret+launch&tag=game", nil))

	if got != "secret launch" || uri != "/things?q=secret+launch&tag=game" {
		t.Errorf("handler got q = %q, RequestURI = %q", got, uri)
	}
	s, ok := rec.Span("ListThings")
	if !ok {
		t.Fatalf("spans = %v", rec.SpanNames())
	}
	if v, ok := telemetrytest.Attr(s, "url.query"); ok {
		t.Errorf("url.query = %q", v.Emit())
	}
	for _, kv := range s.Attributes {
		if v := kv.Value.Emit(); strings.Contains(v, "launch") || strings.Contains(v, "game") {
			t.Errorf("%s = %q holds the query", kv.Key, v)
		}
	}
	if v, _ := telemetrytest.Attr(s, "url.path"); v.AsString() != "/things" {
		t.Errorf("url.path = %v", v)
	}
}

func TestTransportKeepsTheQueryOffSpans(t *testing.T) {
	rec := telemetrytest.Start(t)
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.RawQuery)
		if r.Header.Get("traceparent") == "" {
			t.Error("the call didn't carry the trace")
		}
	}))
	defer srv.Close()
	client := &http.Client{Transport: telemetry.Transport(nil)}

	// A handler that gets a query and calls on without one: the call
	// mustn't pick up the handler's query.
	h := telemetry.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, u := range []string{srv.URL + "/flags?q=secret+launch", srv.URL + "/flags/7"} {
			req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
		}
	}), "incoming")
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/search?q=game", nil))

	if len(got) != 2 || got[0] != "q=secret+launch" || got[1] != "" {
		t.Errorf("server got queries %q", got)
	}
	spans := rec.Spans()
	if len(spans) != 3 {
		t.Fatalf("spans = %v", rec.SpanNames())
	}
	for _, s := range spans {
		for _, kv := range s.Attributes {
			if v := kv.Value.Emit(); strings.Contains(v, "launch") || strings.Contains(v, "game") {
				t.Errorf("%s: %s = %q holds a query", s.Name, kv.Key, v)
			}
		}
	}
}

func TestUntracedRecordsNothing(t *testing.T) {
	rec := telemetrytest.Start(t)
	_, span := otel.Tracer("test").Start(telemetry.Untraced(context.Background()), "poll")
	span.End()
	if len(rec.Spans()) != 0 {
		t.Errorf("spans = %v", rec.SpanNames())
	}
}

func TestAWSAddsMiddleware(t *testing.T) {
	var cfg aws.Config
	telemetry.AWS(&cfg)
	if len(cfg.APIOptions) == 0 {
		t.Error("no middleware added")
	}
}

func TestFlushAfter(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	tel, err := telemetry.Setup(context.Background(), telemetry.Options{Service: "test", Stdout: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	h := telemetry.FlushAfter(tel, func(_ context.Context, n int) (int, error) { return n * 2, nil })
	if got, err := h(context.Background(), 2); got != 4 || err != nil {
		t.Errorf("got %d, %v", got, err)
	}
}
