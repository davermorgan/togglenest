package caller_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/davermorgan/togglenest/libs/go/caller"
)

func TestMiddleware(t *testing.T) {
	var got string
	var gotOK bool
	h := caller.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, gotOK = caller.FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	// Subjects from different providers: Cognito's UUIDs, Google's numbers,
	// others' free text.
	for _, id := range []string{"00000000-0000-4000-8000-000000000001", "108234567890123456789", "auth0|abc123"} {
		t.Run("passes "+id+" on", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set(caller.Header, id)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", rec.Code)
			}
			if !gotOK || got != id {
				t.Fatalf("FromContext = %q, %v; want %q, true", got, gotOK, id)
			}
		})
	}

	for name, value := range map[string]string{
		"missing":   "",
		"too long":  strings.Repeat("a", caller.MaxIDLength+1),
		"space":     "sam smith",
		"non-ASCII": "sám",
		"control":   "sam\x01",
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			gotOK = false
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if value != "" {
				req.Header.Set(caller.Header, value)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if gotOK {
				t.Fatal("handler ran")
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("Content-Type = %q", ct)
			}
			var p map[string]any
			if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
				t.Fatal(err)
			}
			if p["code"] != "unauthorized" {
				t.Fatalf("code = %v", p["code"])
			}
		})
	}
}

func TestFromContextWithout(t *testing.T) {
	if id, ok := caller.FromContext(context.Background()); ok || id != "" {
		t.Fatalf("FromContext = %q, %v; want none", id, ok)
	}
	if id, ok := caller.FromContext(caller.WithID(context.Background(), "sam")); !ok || id != "sam" {
		t.Fatalf("FromContext = %q, %v; want sam", id, ok)
	}
}

func TestACR(t *testing.T) {
	for _, want := range []string{"", "passkey"} {
		got := "not called"
		h := caller.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = caller.ACR(r.Context()) }))
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set(caller.Header, "sam")
		if want != "" {
			r.Header.Set(caller.ACRHeader, want)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != want {
			t.Errorf("ACR = %q, want %q", got, want)
		}
	}
}
