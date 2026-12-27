// Package caller gives services the signed-in user's ID.
//
// The gateway checks the token and sets X-User-Id to its sub, replacing
// anything the client sent (ADR 0006). Services read the caller only through
// this package and never look at tokens.
package caller

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
)

// Header is set by the gateway to the token's sub: who the identity provider
// says the caller is. It's opaque, since any OpenID Connect provider can be
// used, and isn't always a UUID (ADR 0006).
const Header = "X-User-Id"

// MaxIDLength is the longest ID accepted: OpenID Connect allows subjects of
// up to 255 ASCII characters.
const MaxIDLength = 255

// ACRHeader is set by the gateway to the token's acr, if it has one: how
// strongly the caller signed in, in the identity provider's own terms (ADR
// 0029).
const ACRHeader = "X-Auth-Acr"

type (
	contextKey    struct{}
	acrContextKey struct{}
)

// Middleware puts the caller's ID in the request context, and on its span
// and log lines (telemetry.UserID), and their acr. Requests without a valid X-User-Id get
// 401 as Problem Details (RFC 9457), so handlers behind it can rely on
// FromContext.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(Header)
		if !Valid(id) {
			writeUnauthorized(w)
			return
		}
		ctx := telemetry.With(WithID(r.Context(), id), telemetry.UserID.String(id))
		next.ServeHTTP(w, r.WithContext(WithACR(ctx, r.Header.Get(ACRHeader))))
	})
}

// Valid reports whether id can be a caller's ID: 1 to MaxIDLength printable
// ASCII characters, as OpenID Connect allows for a subject.
func Valid(id string) bool {
	if id == "" || len(id) > MaxIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < 0x21 || id[i] > 0x7e {
			return false
		}
	}
	return true
}

// WithID returns a context carrying the caller's ID. Middleware uses it, and
// so can tests that call handlers directly.
func WithID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// FromContext returns the caller's ID, and false if there isn't one.
func FromContext(ctx context.Context) (string, bool) {
	id, _ := ctx.Value(contextKey{}).(string)
	return id, id != ""
}

// WithACR returns a context carrying how strongly the caller signed in.
func WithACR(ctx context.Context, acr string) context.Context {
	return context.WithValue(ctx, acrContextKey{}, acr)
}

// ACR returns how strongly the caller signed in, or "" if their token
// doesn't say.
func ACR(ctx context.Context) string {
	acr, _ := ctx.Value(acrContextKey{}).(string)
	return acr
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "/problems/unauthorized",
		"title":  "Sign in to continue",
		"status": http.StatusUnauthorized,
		"code":   "unauthorized",
	})
}
