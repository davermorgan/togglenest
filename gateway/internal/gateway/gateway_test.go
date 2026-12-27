package gateway_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/davermorgan/togglenest/gateway/internal/gateway"
	"github.com/davermorgan/togglenest/libs/go/telemetry/telemetrytest"
)

// Integration tests for the gateway (ADR 0011): routing, X-User-Id, open
// paths and CORS, with real signed tokens checked against a JWKS served over
// HTTP.

const (
	issuer   = "http://localhost:8190/default"
	audience = "togglenest-web"
	sam      = "00000000-0000-4000-8000-000000000001"
	app      = "https://app.example.com"
)

type keys struct {
	signer jose.Signer
	other  jose.Signer // a key the JWKS doesn't have
	jwks   *httptest.Server
}

func newKeys(t *testing.T) *keys {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 3072)
	otherKey, _ := rsa.GenerateKey(rand.Reader, 3072)
	sign := func(k *rsa.PrivateKey) jose.Signer {
		s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: k, KeyID: "k1", Algorithm: "RS256"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	set := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(set)
	}))
	t.Cleanup(jwks.Close)
	return &keys{signer: sign(key), other: sign(otherKey), jwks: jwks}
}

type claims map[string]any

func (k *keys) token(t *testing.T, signer jose.Signer, c claims) string {
	t.Helper()
	base := claims{
		"iss": issuer, "aud": audience, "sub": sam,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
	for name, v := range c {
		if v == nil {
			delete(base, name)
		} else {
			base[name] = v
		}
	}
	raw, err := jwt.Signed(signer).Claims(map[string]any(base)).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// seen is what the service behind the gateway received.
type seen struct {
	Method, Path, Query, UserID, Authorization, RequestID, Traceparent, ACR string
}

func setup(t *testing.T) (*keys, http.Handler, chan seen) {
	t.Helper()
	k := newKeys(t)
	got := make(chan seen, 1)
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-User-Id"), r.Header.Get("Authorization"), r.Header.Get("X-Request-Id"), r.Header.Get("traceparent"), r.Header.Get("X-Auth-Acr")}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, `{"from":"service"}`)
	}))
	t.Cleanup(service.Close)
	target, _ := url.Parse(service.URL)
	down, _ := url.Parse("http://127.0.0.1:1") // nothing listens here

	verifier := gateway.NewOIDCVerifier(context.Background(), issuer, k.jwks.URL, audience)
	g := gateway.New([]gateway.Route{
		{Service: "flags", Target: target},
		{Service: "identity", Target: target},
		{Service: "down", Target: down},
	}, []string{"/api/flags/ofrep"}, []string{app}, verifier, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return k, g, got
}

func send(h http.Handler, method, path, auth string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func wantMessage(t *testing.T, rec *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["message"] != message {
		t.Fatalf("body = %s, want message %q", rec.Body, message)
	}
}

func TestRoutesToTheService(t *testing.T) {
	k, g, got := setup(t)
	tok := k.token(t, k.signer, nil)

	rec := send(g, http.MethodGet, "/api/identity/me?limit=2", "Bearer "+tok, map[string]string{"X-User-Id": "someone-else"})
	if rec.Code != http.StatusTeapot || rec.Body.String() != `{"from":"service"}` {
		t.Fatalf("response = %d %s, want the service's", rec.Code, rec.Body)
	}
	s := <-got
	if s.Path != "/identity/me" || s.Query != "limit=2" {
		t.Fatalf("service got %s?%s, want /identity/me?limit=2", s.Path, s.Query)
	}
	if s.UserID != sam {
		t.Fatalf("X-User-Id = %q, want the token's sub, not the client's", s.UserID)
	}
	if s.Authorization != "Bearer "+tok {
		t.Fatal("Authorization not passed on, as API Gateway does")
	}
	if rec.Header().Get(gateway.RequestIDHeader) == "" {
		t.Fatal("no request ID")
	}
}

// The service gets the gateway's request ID and the trace, never the
// client's request ID.
func TestPassesOnTheRequestIDAndTrace(t *testing.T) {
	rec := telemetrytest.Start(t)
	k, g, got := setup(t)
	tok := k.token(t, k.signer, nil)

	res := send(g, http.MethodGet, "/api/flags/projects", "Bearer "+tok, map[string]string{
		"X-Request-Id": "made-up",
		"traceparent":  "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01",
	})
	s := <-got
	if id := res.Header().Get(gateway.RequestIDHeader); s.RequestID != id || id == "" {
		t.Errorf("X-Request-Id = %q, want the gateway's %q", s.RequestID, id)
	}
	if !strings.HasPrefix(s.Traceparent, "00-0af7651916cd43dd8448eb211c80319c-") || strings.Contains(s.Traceparent, "b7ad6b7169203331") {
		t.Errorf("traceparent = %q, want the client's trace, from the gateway's span", s.Traceparent)
	}
	if _, ok := rec.Span("GET /api/flags"); !ok {
		t.Errorf("spans = %v", rec.SpanNames())
	}
}

func TestAcceptsCognitoAccessTokens(t *testing.T) {
	// Cognito access tokens have no aud; the client ID is in client_id.
	k, g, got := setup(t)
	tok := k.token(t, k.signer, claims{"aud": nil, "client_id": audience, "token_use": "access"})
	if rec := send(g, http.MethodGet, "/api/identity/me", "Bearer "+tok, nil); rec.Code != http.StatusTeapot {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	<-got
}

func TestRejectsBadTokens(t *testing.T) {
	k, g, _ := setup(t)
	cases := map[string]string{
		"no header":      "",
		"not bearer":     "Basic c2FtOnNhbQ==",
		"empty bearer":   "Bearer ",
		"not a JWT":      "Bearer nonsense",
		"wrong issuer":   "Bearer " + k.token(t, k.signer, claims{"iss": "https://elsewhere.example"}),
		"wrong audience": "Bearer " + k.token(t, k.signer, claims{"aud": "another-app"}),
		"expired":        "Bearer " + k.token(t, k.signer, claims{"exp": time.Now().Add(-time.Minute).Unix()}),
		"unknown key":    "Bearer " + k.token(t, k.other, nil),
		"no sub":         "Bearer " + k.token(t, k.signer, claims{"sub": nil}),
	}
	for name, auth := range cases {
		t.Run(name, func(t *testing.T) {
			wantMessage(t, send(g, http.MethodGet, "/api/identity/me", auth, nil), http.StatusUnauthorized, "Unauthorized")
		})
	}
}

// Any method on an open path needs no token, and the service gets no
// caller, even when there's a valid token or the client sends X-User-Id: it
// checks the SDK key itself (ADR 0007).
func TestOpenPathsNeedNoToken(t *testing.T) {
	k, g, got := setup(t)
	tok := "Bearer " + k.token(t, k.signer, nil)
	for _, c := range []struct{ method, path, auth string }{
		{http.MethodPost, "/api/flags/ofrep/v1/evaluate/flags", ""},
		{http.MethodPost, "/api/flags/ofrep/v1/evaluate/flags/new-checkout", tok},
		{http.MethodGet, "/api/flags/ofrep/v1/configuration", "Bearer sdk-key"},
	} {
		rec := send(g, c.method, c.path, c.auth, map[string]string{"X-User-Id": sam})
		if rec.Code != http.StatusTeapot {
			t.Fatalf("%s: status %d %s", c.path, rec.Code, rec.Body)
		}
		if s := <-got; s.UserID != "" || s.RequestID == "" || s.Authorization != c.auth {
			t.Errorf("%s: service saw %+v", c.path, s)
		}
	}
	// Only those paths: anything else still needs a token.
	for _, p := range []string{"/api/flags/ofrepx", "/api/flags/projects", "/api/identity/ofrep"} {
		wantMessage(t, send(g, http.MethodPost, p, "", nil), http.StatusUnauthorized, "Unauthorized")
	}
}

// How strongly the caller signed in comes from the token only (ADR 0029).
func TestACR(t *testing.T) {
	k, g, got := setup(t)
	spoofed := map[string]string{"X-Auth-Acr": "mfa"}
	for _, c := range []struct {
		path string
		acr  any
		want string
	}{
		{"/api/identity/me", "passkey", "passkey"},
		{"/api/identity/me", nil, ""},
		{"/api/flags/ofrep/v1/configuration", "passkey", ""}, // open: the token isn't read
	} {
		send(g, http.MethodGet, c.path, "Bearer "+k.token(t, k.signer, claims{"acr": c.acr}), spoofed)
		if s := <-got; s.ACR != c.want {
			t.Errorf("%s with acr %v: X-Auth-Acr = %q, want %q", c.path, c.acr, s.ACR, c.want)
		}
	}
}

func TestCORSOnOpenPaths(t *testing.T) {
	_, g, got := setup(t)
	path := "/api/flags/ofrep/v1/evaluate/flags"

	// A preflight from an allowed origin is answered by the gateway.
	rec := send(g, http.MethodOptions, path, "", map[string]string{"Origin": app, "Access-Control-Request-Method": "POST"})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != app ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "X-API-Key") {
		t.Fatalf("preflight = %d %v", rec.Code, rec.Header())
	}
	// From another origin it's answered without CORS headers, so the browser refuses.
	rec = send(g, http.MethodOptions, path, "", map[string]string{"Origin": "https://evil.example", "Access-Control-Request-Method": "POST"})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("preflight from elsewhere = %d %v", rec.Code, rec.Header())
	}
	// The request itself goes to the service, with the headers added.
	rec = send(g, http.MethodPost, path, "", map[string]string{"Origin": app})
	if rec.Code != http.StatusTeapot || rec.Header().Get("Access-Control-Allow-Origin") != app || rec.Header().Get("Access-Control-Expose-Headers") != "ETag, Retry-After" {
		t.Fatalf("request = %d %v", rec.Code, rec.Header())
	}
	<-got
	// Paths that need a token never get CORS headers.
	rec = send(g, http.MethodGet, "/api/flags/projects", "", map[string]string{"Origin": app})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("CORS on a signed-in path: %v", rec.Header())
	}
}

func TestCORSAnyOrigin(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(service.Close)
	target, _ := url.Parse(service.URL)
	g := gateway.New([]gateway.Route{{Service: "flags", Target: target}}, []string{"/api/flags/ofrep"}, []string{"*"}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := send(g, http.MethodPost, "/api/flags/ofrep/v1/evaluate/flags", "", map[string]string{"Origin": "https://anywhere.example"})
	if rec.Code != http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != "https://anywhere.example" {
		t.Fatalf("request = %d %v", rec.Code, rec.Header())
	}
}

func TestUnknownRoutes(t *testing.T) {
	k, g, _ := setup(t)
	tok := "Bearer " + k.token(t, k.signer, nil)
	for _, p := range []string{"/", "/api", "/api/", "/api/nothing/here", "/flags/projects"} {
		t.Run(p, func(t *testing.T) {
			wantMessage(t, send(g, http.MethodGet, p, tok, nil), http.StatusNotFound, "Not Found")
		})
	}
}

func TestServiceDown(t *testing.T) {
	k, g, _ := setup(t)
	rec := send(g, http.MethodGet, "/api/down/me", "Bearer "+k.token(t, k.signer, nil), nil)
	wantMessage(t, rec, http.StatusServiceUnavailable, "Service Unavailable")
}

func TestConfig(t *testing.T) {
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }

	c, err := gateway.LoadConfig(env(map[string]string{
		"OIDC_ISSUER": "http://localhost:8190/default/", "OIDC_AUDIENCE": "togglenest-web",
		"ROUTES":       "flags=http://host.docker.internal:8182, identity=http://localhost:8181",
		"OPEN":         " /api/flags/ofrep, ",
		"CORS_ORIGINS": "https://app.example.com, http://localhost:3000,",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8080 || c.JWKSURL != "http://localhost:8190/default/jwks" || len(c.Routes) != 2 ||
		c.Routes[1].Service != "identity" || c.Routes[1].Target.Host != "localhost:8181" ||
		len(c.Open) != 1 || c.Open[0] != "/api/flags/ofrep" || len(c.CORSOrigins) != 2 {
		t.Fatalf("config = %+v", c)
	}

	c, err = gateway.LoadConfig(env(map[string]string{
		"OIDC_ISSUER": "i", "OIDC_JWKS_URL": "http://keys", "OIDC_AUDIENCE": "a", "ROUTES": "flags=http://f", "PORT": "9000", "CORS_ORIGINS": "*",
	}))
	if err != nil || c.Port != 9000 || c.JWKSURL != "http://keys" || c.CORSOrigins[0] != "*" {
		t.Fatalf("config = %+v, %v", c, err)
	}

	_, err = gateway.LoadConfig(env(map[string]string{
		"PORT": "eighty", "ROUTES": "flags, a/b=http://x, c=nourl",
		"OPEN":         "flags/ofrep, /api/flags/ofrep/, /api/flags, /api/other/ofrep",
		"CORS_ORIGINS": "app.example.com, https://app.example.com/path",
	}))
	if err == nil {
		t.Fatal("want errors")
	}
	for _, want := range []string{"OIDC_ISSUER", "OIDC_AUDIENCE", "PORT", `"flags"`, `"a/b=http://x"`, `"c=nourl"`,
		`"flags/ofrep"`, `"/api/flags/ofrep/"`, `"/api/flags"`, `"/api/other/ofrep"`, `"app.example.com"`, `"https://app.example.com/path"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error doesn't mention %s: %v", want, err)
		}
	}
	if _, err := gateway.LoadConfig(env(map[string]string{"OIDC_ISSUER": "i", "OIDC_AUDIENCE": "a"})); err == nil || !strings.Contains(err.Error(), "ROUTES") {
		t.Fatalf("missing ROUTES: %v", err)
	}
}
