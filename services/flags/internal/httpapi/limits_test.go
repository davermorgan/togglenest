package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/davermorgan/togglenest/libs/go/about"
	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/flags/internal/api"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// Limits (ADR 0032), against a real MongoDB.

func (h *harness) setLimits(t *testing.T, own map[string]any) api.OrganisationLimits {
	t.Helper()
	res := h.do(t, ops, http.MethodPut, "/flags/operator/organisations/"+samsOrg.String()+"/limits", map[string]any{"own": own, "reason": "They asked"})
	if res.Status != http.StatusOK {
		t.Fatalf("set limits: %d %s", res.Status, res.Body)
	}
	var l api.OrganisationLimits
	res.Decode(t, &l)
	return l
}

func TestLimits(t *testing.T) {
	h := newHarness(t)
	h.svc.WithLimits(flags.Limits{Projects: 1, Flags: 1, SDKKeys: 1})
	p := h.project(t)
	base := fmt.Sprintf("/flags/projects/%s", p.Id)
	project := func() servicetest.Response {
		return h.do(t, sam, http.MethodPost, "/flags/projects", map[string]any{"organisationId": samsOrg, "name": "Another"})
	}
	flag := func(key string) servicetest.Response {
		body := checkout()
		body["key"] = key
		return h.do(t, sam, http.MethodPost, base+"/flags", body)
	}
	key := func() servicetest.Response {
		return h.do(t, sam, http.MethodPost, base+"/sdk-keys", map[string]any{"environment": "production", "name": "App"})
	}
	reached := func(what string, res servicetest.Response, title string) {
		t.Helper()
		var problem api.Problem
		res.Decode(t, &problem)
		if res.Status != http.StatusConflict || problem.Code != "limit_reached" || problem.Title != title {
			t.Errorf("%s: %d %s", what, res.Status, res.Body)
		}
	}
	made := func(what string, res servicetest.Response) {
		t.Helper()
		if res.Status != http.StatusCreated {
			t.Errorf("%s: %d %s", what, res.Status, res.Body)
		}
	}
	made("first flag", flag("a"))
	made("first key", key())
	reached("second project", project(), "An organisation can have up to 1 project")
	reached("second flag", flag("b"), "A project can have up to 1 flag")
	reached("second key", key(), "A project can have up to 1 SDK key")

	// Sam's organisation gets more, but only of some.
	l := h.setLimits(t, map[string]any{"projects": 2, "sdkKeys": 2})
	if *l.Defaults.Projects != 1 || *l.Own.Projects != 2 || l.Own.Flags != nil || l.Defaults.RequestsPerSecond != nil {
		t.Errorf("limits = %+v", l)
	}
	made("second project", project())
	made("second key", key())
	reached("third project", project(), "An organisation can have up to 2 projects")
	reached("second flag", flag("b"), "A project can have up to 1 flag")
	// Back to the defaults: what's there stays.
	h.setLimits(t, map[string]any{})
	reached("third project", project(), "An organisation can have up to 1 project")
	var ps api.ProjectList
	h.do(t, sam, http.MethodGet, "/flags/projects?organisationId="+samsOrg.String(), nil).Decode(t, &ps)
	if len(ps.Items) != 2 {
		t.Errorf("projects = %+v", ps.Items)
	}

	var as api.OperatorActionList
	h.do(t, ops, http.MethodGet, "/flags/operator/actions", nil).Decode(t, &as)
	if len(as.Items) != 2 || as.Items[0].Action != "limits_changed" || as.Items[0].Target.Id != samsOrg.String() {
		t.Errorf("actions = %+v", as.Items)
	}
	path := "/flags/operator/organisations/" + samsOrg.String() + "/limits"
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		var body any
		if method == http.MethodPut {
			body = map[string]any{"own": map[string]any{}, "reason": "x"}
		}
		if res := h.do(t, sam, method, path, body); res.Status != http.StatusForbidden {
			t.Errorf("%s as Sam: %d", method, res.Status)
		}
	}
	if res := h.do(t, ops, http.MethodPut, path, map[string]any{"own": map[string]any{"flags": 0}, "reason": "x"}); res.Status != http.StatusBadRequest {
		t.Errorf("no flags: %d", res.Status)
	}
}

func TestEvaluatingTooFast(t *testing.T) {
	h := newHarness(t)
	h.svc.WithLimits(flags.Limits{RequestsPerSecond: 1})
	secret := h.sdkKey(t, h.project(t), "production")
	statuses := map[int]int{}
	for range 15 {
		res := h.evaluate(t, secret, "", "")
		statuses[res.Status]++
		if res.Status == http.StatusTooManyRequests && (res.Header.Get("Retry-After") != "1" || len(res.Body) != 0) {
			t.Errorf("refused with %v %q", res.Header, res.Body)
		}
	}
	if statuses[http.StatusOK] != 10 || statuses[http.StatusTooManyRequests] != 5 {
		t.Errorf("statuses = %v", statuses)
	}
	if c := h.counts(t, "by=project").Items[0]; c.Requests != 10 || c.Refused != 5 {
		t.Errorf("counts = %+v", c)
	}
	*h.now = h.now.Add(time.Second)
	if res := h.evaluate(t, secret, "", ""); res.Status != http.StatusOK {
		t.Errorf("a second later: %d", res.Status)
	}
	// Given more, within a minute.
	h.setLimits(t, map[string]any{"requestsPerSecond": 100})
	*h.now = h.now.Add(time.Minute)
	for range 50 {
		if res := h.evaluate(t, secret, "", ""); res.Status != http.StatusOK {
			t.Fatalf("with its own rate: %d", res.Status)
		}
	}
}

func TestDeployment(t *testing.T) {
	h := newHarness(t)
	h.svc.WithLimits(flags.Limits{Projects: 10}).WithAbout(about.Service{Version: "v1.2.0", Commit: "abc", Telemetry: true})
	var d api.FlagsDeployment
	res := h.do(t, ops, http.MethodGet, "/flags/operator/deployment", nil)
	res.Decode(t, &d)
	if s := d.Service; s.Version != "v1.2.0" || s.Commit == nil || *s.Commit != "abc" || !s.Telemetry || !s.DatabaseReachable {
		t.Errorf("service = %+v", s)
	}
	if d.Limits.Projects == nil || *d.Limits.Projects != 10 || d.Limits.Flags != nil {
		t.Errorf("limits = %+v", d.Limits)
	}
	if res := h.do(t, sam, http.MethodGet, "/flags/operator/deployment", nil); res.Status != http.StatusForbidden {
		t.Errorf("as Sam: %d %s", res.Status, res.Body)
	}
}
