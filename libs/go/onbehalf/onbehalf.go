// Package onbehalf lets a service call another service's API as its own
// caller (ADR 0005).
//
// The gateway checks every token. When a service needs an answer from
// another, it calls that service's API through the gateway with the token
// its own caller sent, so the gateway checks it again and the other service
// applies its own rules to the real caller. Middleware keeps the incoming
// Authorization header in the request's context, and Transport puts it on
// outgoing requests made with that context. Nothing else in a service needs
// to touch the token: it's never parsed, logged or put on spans here.
package onbehalf

import (
	"context"
	"net/http"
)

// Header is the header the token travels in, in both directions.
const Header = "Authorization"

type contextKey struct{}

// Middleware keeps the request's Authorization header, if it has one, for
// calls made with the request's context. Use it only on operations that
// call other services as the caller.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := r.Header.Get(Header); v != "" {
			r = r.WithContext(WithAuthorization(r.Context(), v))
		}
		next.ServeHTTP(w, r)
	})
}

// WithAuthorization returns a context whose outgoing calls carry value as
// their Authorization header. Middleware uses it, and so can tests.
func WithAuthorization(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, contextKey{}, value)
}

// Without returns a context whose outgoing calls carry no Authorization
// header, e.g. for calls to another service's public operations.
func Without(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKey{}, "")
}

// authorization is the header value calls made with ctx carry, if any.
func authorization(ctx context.Context) (string, bool) {
	v, _ := ctx.Value(contextKey{}).(string)
	return v, v != ""
}

// Transport adds the caller's Authorization header, kept by Middleware, to
// each request sent with a context that has one. A request that already has
// the header keeps its own. base is used to send them; nil means
// http.DefaultTransport.
func Transport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return transport{base: base}
}

type transport struct {
	base http.RoundTripper
}

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) {
	v, ok := authorization(r.Context())
	if !ok || r.Header.Get(Header) != "" {
		return t.base.RoundTrip(r)
	}
	// A RoundTripper mustn't change the request it's given.
	r = r.Clone(r.Context())
	r.Header.Set(Header, v)
	return t.base.RoundTrip(r)
}
