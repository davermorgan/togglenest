package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/operator"
	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/flags/internal/api"
)

const (
	ops     = "00000000-0000-4000-8000-000000000001" // in nobody's organisation
	opsWeak = "ops-weak"
	opsDown = "ops-down" // identity can't be asked
)

func (m members) CheckOperator(ctx context.Context) error {
	switch who, _ := ctx.Value(callerKey{}).(string); who {
	case ops:
		return nil
	case opsWeak:
		return &operator.Denied{Code: "step_up_required", Title: "Sign in again", ACRValues: "mfa"}
	case opsDown:
		return errors.New("identity is down")
	}
	return &operator.Denied{Code: "not_operator", Title: "Only operators can do that"}
}

func TestOperatorViews(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	h.flag(t, p, checkout())
	h.flag(t, p, map[string]any{"key": "banner", "name": "Banner", "type": "string",
		"variants": map[string]any{"a": "private words"}, "defaultVariant": "a"})
	res := h.do(t, sam, http.MethodPut, fmt.Sprintf("/flags/projects/%s/flags/new-checkout", p.Id), map[string]any{
		"name": "New checkout", "version": 1, "variants": map[string]any{"on": true, "off": false},
		"environments": map[string]any{"development": map[string]any{"enabled": false, "variant": "on"}, "production": map[string]any{"enabled": true, "variant": "on"}},
	})
	if res.Status != http.StatusOK {
		t.Fatalf("turn on: %d %s", res.Status, res.Body)
	}
	secret := h.sdkKey(t, p, "production")
	base := "/flags/operator/projects"
	get := func(user, path string) servicetest.Response { return h.do(t, user, http.MethodGet, path, nil) }

	var ps api.ProjectList
	get(ops, base+"?organisationId="+samsOrg.String()).Decode(t, &ps)
	if len(ps.Items) != 1 || ps.Items[0].Id != p.Id {
		t.Errorf("projects = %+v", ps)
	}
	ps = api.ProjectList{}
	get(ops, base+"?organisationId="+alexsOrg.String()).Decode(t, &ps)
	if len(ps.Items) != 0 {
		t.Errorf("Alex's projects = %+v", ps)
	}

	var fs api.FlagSummaryList
	res = get(ops, fmt.Sprintf("%s/%s/flags?limit=1", base, p.Id))
	res.Decode(t, &fs)
	if len(fs.Items) != 1 || fs.Items[0].Key != "banner" || len(fs.Items[0].EnabledIn) != 0 || fs.NextCursor == nil {
		t.Fatalf("flags = %s", res.Body)
	}
	if strings.Contains(string(res.Body), "private words") {
		t.Error("a flag's value is shown")
	}
	res = get(ops, fmt.Sprintf("%s/%s/flags?cursor=%s", base, p.Id, *fs.NextCursor))
	fs = api.FlagSummaryList{}
	res.Decode(t, &fs)
	if len(fs.Items) != 1 || fs.Items[0].Key != "new-checkout" || strings.Join(fs.Items[0].EnabledIn, ",") != "production" || fs.NextCursor != nil {
		t.Errorf("more flags = %s", res.Body)
	}

	var ks api.SdkKeyList
	res = get(ops, fmt.Sprintf("%s/%s/sdk-keys", base, p.Id))
	res.Decode(t, &ks)
	if len(ks.Items) != 1 || ks.Items[0].Name != "Web app" || strings.Contains(string(res.Body), secret) {
		t.Errorf("keys = %s", res.Body)
	}

	nowhere := uuid.NewString()
	for path, want := range map[string]int{
		base + "/" + nowhere + "/flags":                       http.StatusNotFound,
		base + "/" + nowhere + "/sdk-keys":                    http.StatusNotFound,
		base + "?cursor=!&organisationId=" + samsOrg.String(): http.StatusBadRequest,
		fmt.Sprintf("%s/%s/flags?cursor=!", base, p.Id):       http.StatusBadRequest,
		fmt.Sprintf("/flags/projects/%s", p.Id):               http.StatusNotFound, // their own access hasn't changed
	} {
		if res := get(ops, path); res.Status != want {
			t.Errorf("%s: %d %s, want %d", path, res.Status, res.Body, want)
		}
	}
}

func TestOperatorViewsAreForOperators(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	for _, path := range []string{
		"/flags/operator/projects?organisationId=" + samsOrg.String(),
		fmt.Sprintf("/flags/operator/projects/%s/flags", p.Id),
		fmt.Sprintf("/flags/operator/projects/%s/sdk-keys", p.Id),
	} {
		for user, want := range map[string]struct {
			status int
			code   string
		}{
			"":      {http.StatusUnauthorized, "unauthorized"},
			sam:     {http.StatusForbidden, "not_operator"}, // even their own
			opsWeak: {http.StatusForbidden, "step_up_required"},
			opsDown: {http.StatusInternalServerError, "internal"},
		} {
			res := h.do(t, user, http.MethodGet, path, nil)
			if res.Status != want.status || res.Code(t) != want.code {
				t.Errorf("%s as %q: %d %s", path, user, res.Status, res.Body)
			}
			var problem api.Problem
			res.Decode(t, &problem)
			if user == opsWeak && (problem.AcrValues == nil || *problem.AcrValues != "mfa") {
				t.Errorf("%s: acrValues = %v", path, problem.AcrValues)
			}
		}
	}
}

// No spelling of an operator path gets round the check.
func TestOperatorPathsSpeltOddly(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	query := "?organisationId=" + samsOrg.String()
	for _, path := range []string{
		"/flags/oper%61tor/projects" + query, "/flags//operator/projects" + query, "/flags/./operator/projects" + query,
		"/flags/projects/../operator/projects" + query, "/flags%2Foperator/projects" + query, "/flags/operator%2Fprojects" + query,
		"/flags/OPERATOR/projects" + query, "/flags/ofrep/../operator/projects/" + p.Id.String() + "/flags",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-User-Id", sam)
		rec := httptest.NewRecorder()
		h.Handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "Web shop") {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}
