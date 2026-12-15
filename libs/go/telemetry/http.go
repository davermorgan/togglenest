package telemetry

import (
	"context"
	"crypto/rand"
	"net/http"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Attributes this package sets. Services define their own for the IDs of
// what they own (e.g. togglenest.flag.key), named as
// docs/development/observability.md says.
const (
	// UserID is the caller's userId (OpenTelemetry's user.id), set by the
	// caller package.
	UserID = attribute.Key("user.id")
	// RequestID is the gateway's ID for the request, from RequestIDHeader.
	RequestID = attribute.Key("togglenest.request.id")
)

// RequestIDHeader carries the gateway's ID for a request to services: set
// by the local gateway, and on Lambda from API Gateway's request ID
// (lambdahttp).
const RequestIDHeader = "X-Request-Id"

// Middleware traces each request, continuing the trace in its traceparent
// header, and records OpenTelemetry's standard HTTP server metrics. Put it
// outermost. Name each request's span after its operation with Operation.
func Middleware(next http.Handler) http.Handler {
	traced := Handler(requestID(next), "request",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			if op, _ := r.Context().Value(operationKey{}).(*string); op != nil && *op != "" {
				return *op
			}
			return r.Method
		}),
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Operation fills this in, so the span keeps its name if otelhttp
		// names it again at the end.
		var op string
		traced.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), operationKey{}, &op)))
	})
}

type operationKey struct{}

// The query string never reaches a span: it can hold what someone searched
// for or filtered by, which is never recorded (observability.md). Handler
// and Transport hide it from otelhttp and give it back underneath, so the
// handler or the server still gets all of it.

type queryKey struct{}

type query struct{ raw, uri string }

// Handler is otelhttp.NewHandler, without the query string on its spans.
func Handler(next http.Handler, operation string, opts ...otelhttp.Option) http.Handler {
	traced := otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, restoreQuery(r))
	}), operation, opts...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traced.ServeHTTP(w, hideQuery(r))
	})
}

// Transport is otelhttp.NewTransport, without the query string on its
// spans: use it for calls to other services and storage.
func Transport(base http.RoundTripper, opts ...otelhttp.Option) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	traced := otelhttp.NewTransport(roundTripper(func(r *http.Request) (*http.Response, error) {
		return base.RoundTrip(restoreQuery(r))
	}), opts...)
	return roundTripper(func(r *http.Request) (*http.Response, error) {
		return traced.RoundTrip(hideQuery(r))
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func hideQuery(r *http.Request) *http.Request {
	if r.URL == nil || (r.URL.RawQuery == "" && !r.URL.ForceQuery) {
		return r
	}
	r = r.WithContext(context.WithValue(r.Context(), queryKey{}, query{raw: r.URL.RawQuery, uri: r.RequestURI}))
	u := *r.URL
	u.RawQuery, u.ForceQuery = "", false
	r.URL = &u
	r.RequestURI, _, _ = strings.Cut(r.RequestURI, "?")
	return r
}

func restoreQuery(r *http.Request) *http.Request {
	q, ok := r.Context().Value(queryKey{}).(query)
	if !ok {
		return r
	}
	// Calls made with this context must not get this query back.
	r = r.WithContext(context.WithValue(r.Context(), queryKey{}, nil))
	u := *r.URL
	u.RawQuery = q.raw
	r.URL = &u
	r.RequestURI = q.uri
	return r
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get(RequestIDHeader); id != "" {
			r = r.WithContext(With(r.Context(), RequestID.String(id)))
		}
		next.ServeHTTP(w, r)
	})
}

// Operation names the request's span after its OpenAPI operation ID, and
// sets its route (the pattern it matched, e.g. "GET /flags/definitions/{flagKey}")
// on the span and the request's metrics.
func Operation(ctx context.Context, operationID, pattern string) {
	if op, _ := ctx.Value(operationKey{}).(*string); op != nil {
		*op = operationID
	}
	span := trace.SpanFromContext(ctx)
	span.SetName(operationID)
	route := pattern
	if _, path, ok := strings.Cut(pattern, " "); ok {
		route = path
	}
	if route == "" {
		return
	}
	span.SetAttributes(attribute.String("http.route", route))
	if l, ok := otelhttp.LabelerFromContext(ctx); ok {
		l.Add(attribute.String("http.route", route))
	}
}

// Error records err on the span in ctx and marks the span failed.
func Error(ctx context.Context, err error) {
	span := trace.SpanFromContext(ctx)
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}

// Untraced returns a context whose work isn't traced, for background work
// that runs often and usually finds nothing to do, such as polling, so it
// doesn't bury real traces. Start a span for the work it does find from a
// context without this.
func Untraced(ctx context.Context) context.Context {
	var c trace.SpanContextConfig
	_, _ = rand.Read(c.TraceID[:])
	_, _ = rand.Read(c.SpanID[:])
	return trace.ContextWithSpanContext(ctx, trace.NewSpanContext(c)) // not sampled
}
