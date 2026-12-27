package operator_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/davermorgan/togglenest/libs/go/operator"
)

func TestMiddleware(t *testing.T) {
	for name, c := range map[string]struct {
		err    error
		status int
		body   map[string]any
	}{
		"an operator": {nil, http.StatusTeapot, nil},
		"anyone else": {&operator.Denied{Code: "not_operator", Title: "No"}, http.StatusForbidden,
			map[string]any{"type": "/problems/not-operator", "title": "No", "status": 403.0, "code": "not_operator"}},
		"signed in weakly": {fmt.Errorf("asked: %w", &operator.Denied{Code: "step_up_required", Title: "Again", ACRValues: "mfa"}), http.StatusForbidden,
			map[string]any{"type": "/problems/step-up-required", "title": "Again", "status": 403.0, "code": "step_up_required", "acrValues": "mfa"}},
		"nobody can say": {errors.New("identity is down"), http.StatusBadGateway, nil},
	} {
		h := operator.Middleware(
			func(context.Context) error { return c.err },
			func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) },
		)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != c.status {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.status)
		}
		if c.body == nil {
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || fmt.Sprint(got) != fmt.Sprint(c.body) {
			t.Errorf("%s: %s", name, rec.Body)
		}
	}
}
