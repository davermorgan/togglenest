package onbehalf_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/davermorgan/togglenest/libs/go/onbehalf"
)

// call runs a request with header (if not "") through Middleware, and from
// inside it makes an outgoing call with the request's context, through
// Transport, to a server that reports the Authorization it got.
func call(t *testing.T, header string, outgoing func(ctx context.Context) context.Context, preset string) string {
	t.Helper()
	var got string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
	}))
	t.Cleanup(upstream.Close)
	client := &http.Client{Transport: onbehalf.Transport(nil)}

	h := onbehalf.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if outgoing != nil {
			ctx = outgoing(ctx)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		if preset != "" {
			req.Header.Set("Authorization", preset)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if req.Header.Get("Authorization") != preset {
			t.Errorf("Transport changed the request it was given")
		}
	}))
	in := httptest.NewRequest(http.MethodGet, "/", nil)
	if header != "" {
		in.Header.Set("Authorization", header)
	}
	h.ServeHTTP(httptest.NewRecorder(), in)
	return got
}

func TestTheCallersTokenIsPassedOn(t *testing.T) {
	if got := call(t, "Bearer abc", nil, ""); got != "Bearer abc" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestNoTokenNoHeader(t *testing.T) {
	if got := call(t, "", nil, ""); got != "" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestWithoutSendsNoToken(t *testing.T) {
	if got := call(t, "Bearer abc", onbehalf.Without, ""); got != "" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestAHeaderAlreadySetIsKept(t *testing.T) {
	if got := call(t, "Bearer abc", nil, "Bearer other"); got != "Bearer other" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestWithAuthorization(t *testing.T) {
	set := func(ctx context.Context) context.Context { return onbehalf.WithAuthorization(ctx, "Bearer xyz") }
	if got := call(t, "", set, ""); got != "Bearer xyz" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestTransportUsesTheBaseItsGiven(t *testing.T) {
	used := false
	base := roundTripper(func(r *http.Request) (*http.Response, error) {
		used = true
		return &http.Response{StatusCode: 204, Body: http.NoBody, Request: r}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "http://example.invalid/", nil)
	req = req.WithContext(onbehalf.WithAuthorization(req.Context(), "Bearer abc"))
	res, err := onbehalf.Transport(base).RoundTrip(req)
	if err != nil || !used || res.StatusCode != 204 {
		t.Fatalf("used = %v, res = %v, err = %v", used, res, err)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
