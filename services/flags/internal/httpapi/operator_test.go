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
		"/flags/operator/usage?organisationId=" + samsOrg.String(),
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

func TestUsage(t *testing.T) {
	h := newHarness(t)
	usage := func(orgs ...uuid.UUID) api.Usage {
		t.Helper()
		path := "/flags/operator/usage?"
		for _, o := range orgs {
			path += "organisationId=" + o.String() + "&"
		}
		res := h.do(t, ops, http.MethodGet, strings.TrimSuffix(path, "&"), nil)
		if res.Status != http.StatusOK {
			t.Fatalf("usage: %d %s", res.Status, res.Body)
		}
		var u api.Usage
		res.Decode(t, &u)
		return u
	}
	if u := usage(samsOrg, alexsOrg); u != (api.Usage{}) {
		t.Errorf("before anything = %+v", u)
	}
	// Two projects and two keys still make one organisation.
	p := h.project(t)
	h.project(t)
	h.sdkKey(t, p, "production")
	h.sdkKey(t, p, "development")
	res := h.do(t, alex, http.MethodPost, "/flags/projects", map[string]any{"organisationId": alexsOrg, "name": "Alex's"})
	if res.Status != http.StatusCreated {
		t.Fatalf("Alex's project: %d", res.Status)
	}
	if u := usage(samsOrg, alexsOrg, uuid.New()); u.WithProject != 2 || u.WithSdkKey != 1 {
		t.Errorf("usage = %+v", u)
	}
	if u := usage(alexsOrg); u.WithProject != 1 || u.WithSdkKey != 0 {
		t.Errorf("Alex's = %+v", u)
	}
	if res := h.do(t, ops, http.MethodGet, "/flags/operator/usage", nil); res.Status != http.StatusBadRequest {
		t.Errorf("no organisations: %d", res.Status)
	}
}

func TestRevokingALeakedKey(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	secret, other := h.sdkKey(t, p, "production"), h.sdkKey(t, p, "development")
	find := func(user, secret string) servicetest.Response {
		return h.do(t, user, http.MethodPost, "/flags/operator/sdk-keys/find", map[string]any{"secret": secret})
	}
	revoke := func(user string, id uuid.UUID, reason string) servicetest.Response {
		return h.do(t, user, http.MethodPost, fmt.Sprintf("/flags/operator/sdk-keys/%s/revoke", id), map[string]any{"reason": reason})
	}
	want := func(what string, res servicetest.Response, status int, code string) {
		t.Helper()
		if res.Status != status || code != "" && res.Code(t) != code {
			t.Errorf("%s: %d %s", what, res.Status, res.Body)
		}
	}
	evaluate := func(secret string) int {
		return h.Do(t, servicetest.Request{Method: http.MethodPost, Path: "/flags/ofrep/v1/evaluate/flags",
			Body: map[string]any{"context": map[string]any{}}, Header: map[string]string{"X-API-Key": secret}}).Status
	}

	// Pasted with a space, as people do.
	res := find(ops, " "+secret+"\n")
	want("find", res, http.StatusOK, "")
	var found api.FoundSdkKey
	res.Decode(t, &found)
	if found.Key.Environment != "production" || found.Key.Revoked != nil || found.Project.Id != p.Id || found.Project.OrganisationId != samsOrg {
		t.Errorf("found = %+v", found)
	}
	id := found.Key.Id
	if strings.Contains(string(res.Body), secret) {
		t.Error("the answer has the secret in it")
	}
	want("another secret", find(ops, "tn_nothing"), http.StatusNotFound, "not_found")
	want("find as Sam", find(sam, secret), http.StatusForbidden, "not_operator")
	want("revoke as Sam", revoke(sam, id, "x"), http.StatusForbidden, "not_operator")
	want("revoke without mfa", revoke(opsWeak, id, "x"), http.StatusForbidden, "step_up_required")
	want("without a reason", revoke(ops, id, " "), http.StatusBadRequest, "validation_failed")
	want("no such key", revoke(ops, uuid.New(), "x"), http.StatusNotFound, "not_found")
	if s := evaluate(secret); s != http.StatusOK {
		t.Fatalf("still working: %d", s)
	}

	want("revoke", revoke(ops, id, " Found on GitHub "), http.StatusOK, "")
	want("again", revoke(ops, id, "x"), http.StatusConflict, "already_revoked")
	if s := evaluate(secret); s != http.StatusUnauthorized {
		t.Errorf("evaluating with it: %d", s)
	}
	if s := evaluate("revoked:" + secret); s != http.StatusUnauthorized {
		t.Errorf("evaluating with a made-up one: %d", s)
	}
	if s := evaluate(other); s != http.StatusOK {
		t.Errorf("evaluating with the other key: %d", s)
	}
	res = find(ops, secret)
	res.Decode(t, &found)
	if found.Key.Revoked == nil {
		t.Errorf("found again = %s", res.Body)
	}

	// Its members see why, until they remove it. The record stays.
	keys := fmt.Sprintf("/flags/projects/%s/sdk-keys", p.Id)
	var l api.SdkKeyList
	h.do(t, sam, http.MethodGet, keys, nil).Decode(t, &l)
	if len(l.Items) != 2 || l.Items[0].Revoked == nil || l.Items[0].Revoked.Reason != "Found on GitHub" || l.Items[1].Revoked != nil {
		t.Errorf("Sam's keys = %+v", l.Items)
	}
	want("remove it", h.do(t, sam, http.MethodDelete, keys+"/"+id.String(), nil), http.StatusNoContent, "")
	want("find once it's gone", find(ops, secret), http.StatusNotFound, "not_found")
	var as api.OperatorActionList
	h.do(t, ops, http.MethodGet, "/flags/operator/actions", nil).Decode(t, &as)
	if len(as.Items) != 1 {
		t.Fatalf("actions = %+v", as)
	}
	if a := as.Items[0]; a.Action != "sdk_key_revoked" || a.Operator.Id != ops || a.Target.Type != "sdk_key" ||
		a.Target.Id != fmt.Sprintf("%s/%s/%s", samsOrg, p.Id, id) || a.Reason == nil || *a.Reason != "Found on GitHub" {
		t.Errorf("action = %+v", a)
	}

	// Too long to be one, so refused before it's looked up.
	res = find(ops, secret+strings.Repeat("0", 200))
	want("too long", res, http.StatusBadRequest, "validation_failed")
	if strings.Contains(string(res.Body), secret) || strings.Contains(h.logs.String(), secret[len("tn_"):]) || strings.Contains(h.logs.String(), "GitHub") {
		t.Error("the secret is in the answer, or it or the reason is in the logs")
	}
}

func TestOperatorActionPages(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	for range 3 {
		var found api.FoundSdkKey
		h.do(t, ops, http.MethodPost, "/flags/operator/sdk-keys/find", map[string]any{"secret": h.sdkKey(t, p, "production")}).Decode(t, &found)
		h.do(t, ops, http.MethodPost, fmt.Sprintf("/flags/operator/sdk-keys/%s/revoke", found.Key.Id), map[string]any{"reason": "x"})
	}
	var first, second api.OperatorActionList
	h.do(t, ops, http.MethodGet, "/flags/operator/actions?limit=2", nil).Decode(t, &first)
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %+v", first)
	}
	h.do(t, ops, http.MethodGet, "/flags/operator/actions?limit=2&cursor="+*first.NextCursor, nil).Decode(t, &second)
	if len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].At.After(first.Items[1].At) {
		t.Errorf("second page = %+v", second)
	}
	if res := h.do(t, ops, http.MethodGet, "/flags/operator/actions?cursor=!", nil); res.Status != http.StatusBadRequest {
		t.Errorf("bad cursor: %d", res.Status)
	}
	if res := h.do(t, sam, http.MethodGet, "/flags/operator/actions", nil); res.Status != http.StatusForbidden {
		t.Errorf("as Sam: %d", res.Status)
	}
}

// Suspended (ADR 0030): everything can be seen, and nothing changed.
func TestSuspendedOrganisation(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	h.flag(t, p, checkout())
	secret := h.sdkKey(t, p, "production")
	h.who["suspended"] = samsOrg
	base := fmt.Sprintf("/flags/projects/%s", p.Id)
	for _, path := range []string{"/flags/projects?organisationId=" + samsOrg.String(), base, base + "/flags", base + "/flags/new-checkout", base + "/sdk-keys"} {
		if res := h.do(t, sam, http.MethodGet, path, nil); res.Status != http.StatusOK {
			t.Errorf("GET %s: %d %s", path, res.Status, res.Body)
		}
	}
	for _, c := range []servicetest.Request{
		{Method: http.MethodPost, Path: "/flags/projects", Body: map[string]any{"organisationId": samsOrg, "name": "Another"}},
		{Method: http.MethodPost, Path: base + "/flags", Body: map[string]any{"key": "b", "name": "B", "type": "boolean", "variants": map[string]any{"on": true}, "defaultVariant": "on"}},
		{Method: http.MethodPut, Path: base + "/flags/new-checkout", Body: map[string]any{"name": "New checkout", "version": 1, "variants": map[string]any{"on": true, "off": false},
			"environments": map[string]any{"development": map[string]any{"enabled": true, "variant": "on"}, "production": map[string]any{"enabled": true, "variant": "on"}}}},
		{Method: http.MethodDelete, Path: base + "/flags/new-checkout"},
		{Method: http.MethodPost, Path: base + "/sdk-keys", Body: map[string]any{"environment": "production", "name": "Another"}},
	} {
		if res := h.do(t, sam, c.Method, c.Path, c.Body); res.Status != http.StatusForbidden || res.Code(t) != "organisation_suspended" {
			t.Errorf("%s %s: %d %s", c.Method, c.Path, res.Status, res.Body)
		}
	}
	// Their customers' apps carry on.
	evaluate := func() int {
		return h.Do(t, servicetest.Request{Method: http.MethodPost, Path: "/flags/ofrep/v1/evaluate/flags",
			Body: map[string]any{"context": map[string]any{}}, Header: map[string]string{"X-API-Key": secret}}).Status
	}
	if s := evaluate(); s != http.StatusOK {
		t.Errorf("evaluating: %d", s)
	}
	// A leaked key can still be stopped.
	var l api.SdkKeyList
	h.do(t, sam, http.MethodGet, base+"/sdk-keys", nil).Decode(t, &l)
	if res := h.do(t, sam, http.MethodDelete, base+"/sdk-keys/"+l.Items[0].Id.String(), nil); res.Status != http.StatusNoContent {
		t.Errorf("revoke: %d %s", res.Status, res.Body)
	}
	if s := evaluate(); s != http.StatusUnauthorized {
		t.Errorf("evaluating once it's revoked: %d", s)
	}
	// A suspended account can't even look.
	h.who[sam+" suspended"] = samsOrg
	for _, path := range []string{base, "/flags/projects?organisationId=" + samsOrg.String()} {
		if res := h.do(t, sam, http.MethodGet, path, nil); res.Status != http.StatusForbidden || res.Code(t) != "account_suspended" {
			t.Errorf("GET %s with a suspended account: %d %s", path, res.Status, res.Body)
		}
	}
}

func TestRemovingAnOrganisation(t *testing.T) {
	h := newHarness(t)
	p, second := h.project(t), h.project(t)
	h.flag(t, p, checkout())
	h.flag(t, second, checkout())
	secret := h.sdkKey(t, p, "production")
	res := h.do(t, alex, http.MethodPost, "/flags/projects", map[string]any{"organisationId": alexsOrg, "name": "Alex's"})
	var alexs api.Project
	res.Decode(t, &alexs)
	remove := func(user string) servicetest.Response {
		return h.do(t, user, http.MethodPost, "/flags/operator/organisations/"+samsOrg.String()+"/remove", map[string]any{"reason": "Closed"})
	}
	if res := remove(sam); res.Status != http.StatusForbidden || res.Code(t) != "not_operator" {
		t.Errorf("as Sam: %d %s", res.Status, res.Body)
	}
	// Doing it again is fine, and isn't recorded twice.
	for range 2 {
		if res := remove(ops); res.Status != http.StatusNoContent {
			t.Fatalf("remove: %d %s", res.Status, res.Body)
		}
	}
	for _, id := range []uuid.UUID{p.Id, second.Id} {
		if res := h.do(t, ops, http.MethodGet, fmt.Sprintf("/flags/operator/projects/%s/flags", id), nil); res.Status != http.StatusNotFound {
			t.Errorf("project %s: %d", id, res.Status)
		}
	}
	if res := h.do(t, ops, http.MethodPost, "/flags/operator/sdk-keys/find", map[string]any{"secret": secret}); res.Status != http.StatusNotFound {
		t.Errorf("the key: %d", res.Status)
	}
	if res := h.do(t, alex, http.MethodGet, "/flags/projects/"+alexs.Id.String(), nil); res.Status != http.StatusOK {
		t.Errorf("Alex's project: %d", res.Status)
	}
	var as api.OperatorActionList
	h.do(t, ops, http.MethodGet, "/flags/operator/actions", nil).Decode(t, &as)
	if len(as.Items) != 1 || as.Items[0].Action != "organisation_removed" || as.Items[0].Target.Id != samsOrg.String() {
		t.Errorf("actions = %+v", as.Items)
	}
}
