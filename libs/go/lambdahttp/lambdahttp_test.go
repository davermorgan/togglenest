package lambdahttp_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/lambdahttp"
)

const sam = "00000000-0000-4000-8000-000000000001"

func event(path string, headers map[string]string, claims map[string]string) events.APIGatewayV2HTTPRequest {
	e := events.APIGatewayV2HTTPRequest{
		Version:        "2.0",
		RawPath:        path,
		RawQueryString: "limit=2",
		Headers:        headers,
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet, Path: path},
		},
	}
	if claims != nil {
		e.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{
			JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: claims},
		}
	}
	return e
}

func TestHandler(t *testing.T) {
	var got *http.Request
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, `{"ok":true}`)
	})

	e := event("/api/identity/me", map[string]string{"x-user-id": "spoofed", "accept": "application/json"}, map[string]string{"sub": sam})
	res, err := lambdahttp.Handler(h)(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusTeapot || res.Body != `{"ok":true}` {
		t.Fatalf("response = %d %s", res.StatusCode, res.Body)
	}
	if got.URL.Path != "/identity/me" || got.URL.RawQuery != "limit=2" {
		t.Fatalf("handler got %s?%s, want /identity/me?limit=2", got.URL.Path, got.URL.RawQuery)
	}
	if v := got.Header.Values(caller.Header); len(v) != 1 || v[0] != sam {
		t.Fatalf("X-User-Id = %v, want only the token's sub", v)
	}
	if got.Header.Get("Accept") != "application/json" {
		t.Fatal("other headers not passed on")
	}
}

func TestPrepare(t *testing.T) {
	paths := map[string]string{
		"/api/identity/me": "/identity/me",
		"/api":             "/",
		"/api/":            "/",
		"/apiary":          "/apiary",
		"/identity/me":     "/identity/me",
	}
	for in, want := range paths {
		e := lambdahttp.Prepare(event(in, nil, nil))
		if e.RawPath != want || e.RequestContext.HTTP.Path != want {
			t.Errorf("%s became %s and %s, want %s", in, e.RawPath, e.RequestContext.HTTP.Path, want)
		}
	}

	// No authorizer (an open path, ADR 0007), or no sub: no X-User-Id at
	// all, so a service that needs a caller answers 401.
	for name, claims := range map[string]map[string]string{"no authorizer": nil, "no sub": {"client_id": "web"}} {
		e := lambdahttp.Prepare(event("/api/flags/ofrep/v1/evaluate/flags", map[string]string{"X-User-Id": sam}, claims))
		for h := range e.Headers {
			if http.CanonicalHeaderKey(h) == caller.Header {
				t.Errorf("%s: X-User-Id kept from the client", name)
			}
		}
	}

	// X-Auth-Acr is the token's acr, never the client's (ADR 0029).
	for want, claims := range map[string]map[string]string{"passkey": {"sub": sam, "acr": "passkey"}, "": {"sub": sam}} {
		e := lambdahttp.Prepare(event("/api/identity/me", map[string]string{"X-Auth-Acr": "mfa"}, claims))
		if got := e.Headers["x-auth-acr"]; got != want || e.Headers["X-Auth-Acr"] != "" {
			t.Errorf("headers = %v, want an acr of %q", e.Headers, want)
		}
	}

	// An authorizer without JWT claims (e.g. IAM) is ignored too.
	e := event("/api/identity/me", nil, nil)
	e.RequestContext.Authorizer = &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{}
	if _, ok := lambdahttp.Prepare(e).Headers["x-user-id"]; ok {
		t.Error("X-User-Id set without a JWT")
	}

	// X-Request-Id is API Gateway's request ID, never the client's.
	e = event("/api/identity/me", map[string]string{"X-Request-Id": "made-up"}, nil)
	e.RequestContext.RequestID = "gw-123"
	if got := lambdahttp.Prepare(e).Headers; got["x-request-id"] != "gw-123" || got["X-Request-Id"] != "" {
		t.Errorf("headers = %v, want x-request-id from API Gateway", got)
	}
	e.RequestContext.RequestID = ""
	if got := lambdahttp.Prepare(e).Headers; got["x-request-id"] != "" || got["X-Request-Id"] != "" {
		t.Errorf("headers = %v, want no request ID", got)
	}
}

func TestOnLambda(t *testing.T) {
	t.Setenv("AWS_LAMBDA_RUNTIME_API", "")
	if lambdahttp.OnLambda() {
		t.Fatal("not on Lambda")
	}
	t.Setenv("AWS_LAMBDA_RUNTIME_API", "127.0.0.1:9001")
	if !lambdahttp.OnLambda() {
		t.Fatal("on Lambda")
	}
}
