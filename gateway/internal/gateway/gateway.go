// Package gateway is a local stand-in for AWS API Gateway (HTTP API), for
// Docker Compose only (ADR 0004). It does what the real one is set up to do
// in deploy/terraform/modules/http-api, and nothing more: no business logic.
//
// For each request it:
//
//   - picks the service from the path: /api/<service>/... goes to that
//     service as /<service>/... (ADR 0004);
//   - checks the bearer token like API Gateway's JWT authorizer: signature,
//     issuer, expiry, and the audience in aud or client_id. Except on the
//     open paths, which, like API Gateway's routes without an authorizer,
//     need no token and pass on no caller: the service checks them itself,
//     like OFREP's SDK keys (ADR 0007);
//   - sets X-User-Id to the token's sub (ADR 0006), X-Auth-Acr to its acr (ADR
//     0029) and X-Request-Id to its request ID, replacing anything the client sent;
//   - answers CORS on the open paths for the allowed origins, as API
//     Gateway's CORS configuration does, so browser SDKs on other sites can
//     evaluate flags (ADR 0007);
//   - traces the request, and passes the trace on to the service in
//     traceparent (ADR 0010);
//   - answers its own errors with API Gateway's bodies, e.g.
//     {"message":"Unauthorized"}.
package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
)

// Prefix is where the API is on the web app's origin (ADR 0004).
const Prefix = "/api"

// RequestIDHeader is the response header API Gateway puts its request ID in.
const RequestIDHeader = "Apigw-Requestid"

// Identity is what a token says about its caller.
type Identity struct {
	Subject string
	// ACR is how strongly they signed in, or "" if the token doesn't say.
	ACR string
}

// Verifier checks a bearer token and returns who it's for.
type Verifier interface {
	Verify(ctx context.Context, token string) (Identity, error)
}

// Route sends /api/<Service>/... to Target.
type Route struct {
	Service string
	Target  *url.URL
}

// Gateway is the gateway's http.Handler.
type Gateway struct {
	handler  http.Handler
	routes   map[string]*httputil.ReverseProxy
	open     []string
	origins  []string
	verifier Verifier
	log      *slog.Logger
}

// New returns a gateway for routes. Any method on the open paths, and on
// everything under them, needs no token; browsers on origins may call them.
func New(routes []Route, open, origins []string, verifier Verifier, log *slog.Logger) *Gateway {
	g := &Gateway{routes: map[string]*httputil.ReverseProxy{}, open: open, origins: origins, verifier: verifier, log: log}
	// Calls to services are spans, and carry the trace on.
	traced := telemetry.Transport(http.DefaultTransport)
	for _, r := range routes {
		g.routes[r.Service] = proxyTo(r, traced, log)
	}
	// Each request is a span, named like "GET /api/flags".
	g.handler = telemetry.Handler(http.HandlerFunc(g.serve), "gateway",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			if s := service(r.URL.Path); s != "" {
				return r.Method + " " + Prefix + "/" + s
			}
			return r.Method
		}),
	)
	return g
}

func proxyTo(r Route, transport http.RoundTripper, log *slog.Logger) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(r.Target)
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, Prefix)
			pr.Out.URL.RawPath = ""
			pr.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			log.WarnContext(req.Context(), "service unavailable", "service", r.Service, "error", err)
			writeMessage(w, http.StatusServiceUnavailable, "Service Unavailable")
		},
	}
}

// service returns the service a path is for, or "" if it isn't under Prefix.
func service(path string) string {
	rest, ok := strings.CutPrefix(path, Prefix+"/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.handler.ServeHTTP(w, r)
}

func (g *Gateway) serve(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	id := requestID()
	w.Header().Set(RequestIDHeader, id)
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	defer func() {
		g.log.InfoContext(r.Context(), "request",
			"requestId", id, "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "ms", time.Since(start).Milliseconds())
	}()

	name := service(r.URL.Path)
	proxy, ok := g.routes[name]
	if !ok {
		writeMessage(rec, http.StatusNotFound, "Not Found")
		return
	}

	open := g.isOpen(r.URL.Path)
	if open && g.cors(rec, r) {
		return // a preflight, answered
	}

	var who Identity
	if !open {
		token, ok := bearer(r.Header.Get("Authorization"))
		if !ok {
			writeMessage(rec, http.StatusUnauthorized, "Unauthorized")
			return
		}
		var err error
		who, err = g.verifier.Verify(r.Context(), token)
		if err != nil {
			g.log.InfoContext(r.Context(), "token rejected", "requestId", id, "error", err)
			writeMessage(rec, http.StatusUnauthorized, "Unauthorized")
			return
		}
	}

	out := r.Clone(r.Context())
	out.Header.Del(caller.Header) // never the client's
	out.Header.Del(caller.ACRHeader)
	if who.Subject != "" {
		out.Header.Set(caller.Header, who.Subject)
	}
	if who.ACR != "" {
		out.Header.Set(caller.ACRHeader, who.ACR)
	}
	out.Header.Set(telemetry.RequestIDHeader, id) // nor this
	// Without a trace (no telemetry set up), don't pass on the client's.
	out.Header.Del("traceparent")
	out.Header.Del("tracestate")
	proxy.ServeHTTP(rec, out)
}

// isOpen reports whether path is on an open path, which API Gateway routes
// without its authorizer: no token is checked, even if one is sent.
func (g *Gateway) isOpen(path string) bool {
	for _, p := range g.open {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// cors adds CORS headers for an allowed origin, as API Gateway's CORS
// configuration does, and answers a preflight itself. It reports whether it
// answered.
func (g *Gateway) cors(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	allowed := origin != "" && (slices.Contains(g.origins, "*") || slices.Contains(g.origins, origin))
	if allowed {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Expose-Headers", "ETag, Retry-After")
	}
	if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
		return false
	}
	if allowed {
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, If-None-Match")
		w.Header().Set("Access-Control-Max-Age", "3600")
	}
	w.WriteHeader(http.StatusNoContent)
	return true
}

func bearer(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

func requestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// writeMessage answers the way API Gateway does: a JSON body with a message.
func writeMessage(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": message})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
