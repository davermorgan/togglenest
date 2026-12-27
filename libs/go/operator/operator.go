// Package operator keeps a service's operator operations to the people who
// run the deployment (ADR 0029). Who they are isn't decided here: Middleware
// is given a function that asks.
package operator

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Denied is the answer when the caller may not: they aren't an operator, or
// didn't sign in strongly enough.
type Denied struct {
	// Code and Title are the Problem's: not_operator or step_up_required.
	Code, Title string
	// ACRValues is what to sign in with, for step_up_required.
	ACRValues string
}

func (d *Denied) Error() string { return "operators only: " + d.Code }

// Middleware lets a request through if check returns nil. If it returns a
// Denied, the answer is 403 as Problem Details (RFC 9457). Any other error
// goes to fail, as nobody could say whether they're an operator.
func Middleware(check func(context.Context) error, fail func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := check(r.Context())
			var denied *Denied
			switch {
			case err == nil:
				next.ServeHTTP(w, r)
			case errors.As(err, &denied):
				write(w, denied)
			default:
				fail(w, r, err)
			}
		})
	}
}

func write(w http.ResponseWriter, d *Denied) {
	body := map[string]any{
		"type":   "/problems/" + strings.ReplaceAll(d.Code, "_", "-"),
		"title":  d.Title,
		"status": http.StatusForbidden,
		"code":   d.Code,
	}
	if d.ACRValues != "" {
		body["acrValues"] = d.ACRValues
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(body)
}
