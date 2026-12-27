package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/flags/internal/api"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
	"github.com/davermorgan/togglenest/services/flags/internal/httpapi"
	"github.com/davermorgan/togglenest/services/flags/internal/store"
)

// Integration tests (ADR 0011): every operation through the real handler and
// middleware, against a real MongoDB, with every response checked against
// the spec. Membership comes from a fake: the identity service's own tests
// cover its side, and the Compose stack runs them together.

var mongoClient *mongo.Client

func TestMain(m *testing.M) { os.Exit(servicetest.Mongo(m, &mongoClient)) }

const (
	sam  = "00000000-0000-4000-8000-000000000002"
	alex = "00000000-0000-4000-8000-000000000003"
)

var (
	samsOrg  = uuid.MustParse("01940000-0000-7000-8000-00000000000a")
	alexsOrg = uuid.MustParse("01940000-0000-7000-8000-00000000000b")
)

// members is who's in which organisation, by caller (X-User-Id). The flags
// service gets the caller's token, not their ID, for the identity service;
// in these tests the fake reads the ID the middleware put in the context.
type members map[string]uuid.UUID

func (m members) Membership(ctx context.Context, org uuid.UUID) (flags.Membership, error) {
	who, _ := ctx.Value(callerKey{}).(string)
	if m[who+" suspended"] == org {
		return flags.Membership{}, flags.ErrAccountSuspended
	}
	if m[who] == org {
		return flags.Membership{Role: "owner", Suspended: m["suspended"] == org}, nil
	}
	return flags.Membership{}, flags.ErrNotMember
}

type callerKey struct{}

type harness struct {
	*servicetest.Client
	logs *bytes.Buffer
	who  members
	svc  *flags.Service
	now  *time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st := store.New(mongoClient, servicetest.Database(t, mongoClient))
	if err := st.EnsureIndexes(context.Background()); err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	who := members{sam: samsOrg, alex: alexsOrg}
	now := time.Now()
	svc := flags.NewService(st, who).WithClock(func() time.Time { return now })
	h, err := httpapi.NewHandler(svc, telemetry.NewLogger(logs, slog.LevelDebug))
	if err != nil {
		t.Fatal(err)
	}
	// Tell the fake members who's asking.
	withCaller := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, r.Header.Get("X-User-Id"))))
	})
	doc, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	return &harness{Client: servicetest.NewClient(t, withCaller, doc), logs: logs, who: who, svc: svc, now: &now}
}

func (h *harness) do(t *testing.T, user, method, path string, body any) servicetest.Response {
	t.Helper()
	return h.Do(t, servicetest.Request{User: user, Method: method, Path: path, Body: body})
}

func (h *harness) project(t *testing.T) api.Project {
	t.Helper()
	res := h.do(t, sam, http.MethodPost, "/flags/projects", map[string]any{"organisationId": samsOrg, "name": "Web shop"})
	if res.Status != http.StatusCreated {
		t.Fatalf("create project: %d %s", res.Status, res.Body)
	}
	var p api.Project
	res.Decode(t, &p)
	return p
}

func (h *harness) flag(t *testing.T, p api.Project, body map[string]any) api.Flag {
	t.Helper()
	res := h.do(t, sam, http.MethodPost, fmt.Sprintf("/flags/projects/%s/flags", p.Id), body)
	if res.Status != http.StatusCreated {
		t.Fatalf("create flag: %d %s", res.Status, res.Body)
	}
	var f api.Flag
	res.Decode(t, &f)
	return f
}

func (h *harness) sdkKey(t *testing.T, p api.Project, env string) string {
	t.Helper()
	res := h.do(t, sam, http.MethodPost, fmt.Sprintf("/flags/projects/%s/sdk-keys", p.Id), map[string]any{"environment": env, "name": "Web app"})
	if res.Status != http.StatusCreated {
		t.Fatalf("create key: %d %s", res.Status, res.Body)
	}
	var k api.CreatedSdkKey
	res.Decode(t, &k)
	return k.Secret
}

func checkout() map[string]any {
	return map[string]any{"key": "new-checkout", "name": "New checkout", "type": "boolean",
		"variants": map[string]any{"on": true, "off": false}, "defaultVariant": "on"}
}

func TestProjects(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	if p.OrganisationId != samsOrg || len(p.Environments) != 2 || p.Environments[0].Key != "development" {
		t.Fatalf("project = %+v", p)
	}
	res := h.do(t, sam, http.MethodGet, "/flags/projects/"+p.Id.String(), nil)
	if res.Status != http.StatusOK {
		t.Fatalf("get: %d %s", res.Status, res.Body)
	}
	// Alex's organisation can't see it: it's as if it didn't exist.
	if res := h.do(t, alex, http.MethodGet, "/flags/projects/"+p.Id.String(), nil); res.Status != http.StatusNotFound || res.Code(t) != "not_found" {
		t.Fatalf("alex gets it: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, alex, http.MethodGet, "/flags/projects?organisationId="+samsOrg.String(), nil); res.Status != http.StatusForbidden || res.Code(t) != "not_member" {
		t.Fatalf("alex lists sam's: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, alex, http.MethodPost, "/flags/projects", map[string]any{"organisationId": samsOrg, "name": "x"}); res.Status != http.StatusForbidden {
		t.Fatalf("alex makes one in sam's: %d %s", res.Status, res.Body)
	}

	// Paging.
	h.project(t)
	h.project(t)
	seen := 0
	path := "/flags/projects?limit=2&organisationId=" + samsOrg.String()
	for {
		res := h.do(t, sam, http.MethodGet, path, nil)
		var list api.ProjectList
		res.Decode(t, &list)
		seen += len(list.Items)
		if list.NextCursor == nil {
			break
		}
		path = "/flags/projects?limit=2&organisationId=" + samsOrg.String() + "&cursor=" + *list.NextCursor
	}
	if seen != 3 {
		t.Fatalf("saw %d projects, want 3", seen)
	}
	if res := h.do(t, sam, http.MethodGet, "/flags/projects?cursor=%25%25&organisationId="+samsOrg.String(), nil); res.Status != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d %s", res.Status, res.Body)
	}
}

func TestFlags(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	base := fmt.Sprintf("/flags/projects/%s/flags", p.Id)

	f := h.flag(t, p, checkout())
	if f.Version != 1 || f.Environments["production"].Enabled || f.Environments["production"].Variant != "on" {
		t.Fatalf("flag = %+v", f)
	}
	if res := h.do(t, sam, http.MethodPost, base, checkout()); res.Status != http.StatusConflict || res.Code(t) != "flag_exists" {
		t.Fatalf("duplicate: %d %s", res.Status, res.Body)
	}

	// Turn it on in production.
	change := map[string]any{
		"name": "New checkout", "variants": f.Variants, "version": 1,
		"environments": map[string]any{
			"development": map[string]any{"enabled": true, "variant": "on"},
			"production":  map[string]any{"enabled": true, "variant": "on"},
		},
	}
	res := h.do(t, sam, http.MethodPut, base+"/new-checkout", change)
	var updated api.Flag
	res.Decode(t, &updated)
	if res.Status != http.StatusOK || updated.Version != 2 || !updated.Environments["production"].Enabled {
		t.Fatalf("update: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, sam, http.MethodPut, base+"/new-checkout", change); res.Status != http.StatusConflict || res.Code(t) != "version_conflict" {
		t.Fatalf("stale update: %d %s", res.Status, res.Body)
	}
	change["version"] = 2
	change["environments"] = map[string]any{"production": map[string]any{"enabled": true, "variant": "maybe"}}
	if res := h.do(t, sam, http.MethodPut, base+"/new-checkout", change); res.Status != http.StatusBadRequest || res.Code(t) != "validation_failed" {
		t.Fatalf("invalid update: %d %s", res.Status, res.Body)
	}

	// Values come back exactly: whole numbers stay whole.
	h.flag(t, p, map[string]any{"key": "page-size", "type": "integer", "variants": map[string]any{"small": 10, "large": 50}, "defaultVariant": "small"})
	res = h.do(t, sam, http.MethodGet, base+"/page-size", nil)
	if res.Status != http.StatusOK || !strings.Contains(string(res.Body), `"small":10`) {
		t.Fatalf("get: %d %s", res.Status, res.Body)
	}

	res = h.do(t, sam, http.MethodGet, base+"?limit=1", nil)
	var list api.FlagList
	res.Decode(t, &list)
	if len(list.Items) != 1 || list.Items[0].Key != "new-checkout" || list.NextCursor == nil {
		t.Fatalf("list: %s", res.Body)
	}
	res = h.do(t, sam, http.MethodGet, base+"?limit=1&cursor="+*list.NextCursor, nil)
	res.Decode(t, &list)
	if len(list.Items) != 1 || list.Items[0].Key != "page-size" || list.NextCursor != nil {
		t.Fatalf("second page: %s", res.Body)
	}

	if res := h.do(t, sam, http.MethodDelete, base+"/page-size", nil); res.Status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", res.Status, res.Body)
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if res := h.do(t, sam, method, base+"/page-size", nil); res.Status != http.StatusNotFound {
			t.Fatalf("%s deleted: %d %s", method, res.Status, res.Body)
		}
	}
	change["environments"] = updated.Environments
	if res := h.do(t, sam, http.MethodPut, base+"/page-size", change); res.Status != http.StatusNotFound {
		t.Fatalf("update deleted: %d %s", res.Status, res.Body)
	}

	// Validation: by the spec, and by the rules the spec can't express.
	for name, body := range map[string]map[string]any{
		"bad key":       {"key": "-x", "type": "boolean", "variants": map[string]any{"on": true}, "defaultVariant": "on"},
		"unknown type":  {"key": "x", "type": "date", "variants": map[string]any{"on": true}, "defaultVariant": "on"},
		"no variants":   {"key": "x", "type": "boolean", "variants": map[string]any{}, "defaultVariant": "on"},
		"wrong type":    {"key": "x", "type": "boolean", "variants": map[string]any{"on": "yes"}, "defaultVariant": "on"},
		"bad default":   {"key": "x", "type": "boolean", "variants": map[string]any{"on": true}, "defaultVariant": "off"},
		"unknown field": {"key": "x", "type": "boolean", "variants": map[string]any{"on": true}, "defaultVariant": "on", "rules": []any{}},
	} {
		if res := h.do(t, sam, http.MethodPost, base, body); res.Status != http.StatusBadRequest || res.Code(t) != "validation_failed" {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	// Someone else's project.
	if res := h.do(t, alex, http.MethodPost, base, checkout()); res.Status != http.StatusNotFound {
		t.Errorf("alex: %d %s", res.Status, res.Body)
	}
	if !strings.Contains(h.logs.String(), `"msg":"flag changed"`) || !strings.Contains(h.logs.String(), `"togglenest.flag.key":"new-checkout"`) {
		t.Errorf("logs don't record the change: %s", h.logs)
	}
}

func TestSDKKeys(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	base := fmt.Sprintf("/flags/projects/%s/sdk-keys", p.Id)

	secret := h.sdkKey(t, p, "production")
	if !strings.HasPrefix(secret, "tn_") {
		t.Fatalf("secret = %q", secret)
	}
	res := h.do(t, sam, http.MethodGet, base, nil)
	var list api.SdkKeyList
	res.Decode(t, &list)
	if len(list.Items) != 1 || !strings.HasPrefix(secret, list.Items[0].Hint) || strings.Contains(string(res.Body), secret) {
		t.Fatalf("list: %s", res.Body)
	}
	if strings.Contains(h.logs.String(), secret) {
		t.Fatal("the secret was logged")
	}
	if res := h.do(t, sam, http.MethodPost, base, map[string]any{"environment": "staging", "name": "x"}); res.Status != http.StatusBadRequest {
		t.Fatalf("unknown environment: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, alex, http.MethodGet, base, nil); res.Status != http.StatusNotFound {
		t.Fatalf("alex lists: %d %s", res.Status, res.Body)
	}

	if res := h.do(t, sam, http.MethodDelete, base+"/"+list.Items[0].Id.String(), nil); res.Status != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, sam, http.MethodDelete, base+"/"+list.Items[0].Id.String(), nil); res.Status != http.StatusNotFound {
		t.Fatalf("revoke again: %d %s", res.Status, res.Body)
	}
	// A revoked key evaluates nothing.
	res = h.Do(t, servicetest.Request{Method: http.MethodPost, Path: "/flags/ofrep/v1/evaluate/flags", Body: map[string]any{"context": map[string]any{}}, Header: map[string]string{"X-API-Key": secret}})
	if res.Status != http.StatusUnauthorized {
		t.Fatalf("revoked key: %d %s", res.Status, res.Body)
	}
}

// OFREP, the way an OpenFeature provider calls it (ADR 0001).
func TestOFREP(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	h.flag(t, p, checkout())
	h.flag(t, p, map[string]any{"key": "banner", "type": "object",
		"variants": map[string]any{"winter": map[string]any{"text": "Snow!", "colour": "blue"}}, "defaultVariant": "winter"})
	secret := h.sdkKey(t, p, "production")

	ofrep := func(path string, header map[string]string, body any) servicetest.Response {
		if header == nil {
			header = map[string]string{"X-API-Key": secret}
		}
		return h.Do(t, servicetest.Request{Method: http.MethodPost, Path: "/flags/ofrep/v1/evaluate/flags" + path, Header: header, Body: body})
	}
	ctxBody := map[string]any{"context": map[string]any{"targetingKey": "user-1", "plan": "pro"}}

	// Off: reason DISABLED and no value, so the SDK uses the code default.
	res := ofrep("/new-checkout", nil, ctxBody)
	if res.Status != http.StatusOK || strings.Contains(string(res.Body), "value") || !strings.Contains(string(res.Body), `"reason":"DISABLED"`) {
		t.Fatalf("off: %d %s", res.Status, res.Body)
	}
	res = ofrep("", nil, ctxBody)
	etag := res.Header.Get("ETag")
	if res.Status != http.StatusOK || etag == "" {
		t.Fatalf("bulk: %d %s", res.Status, res.Body)
	}
	// Nothing changed: 304.
	if res := ofrep("", map[string]string{"X-API-Key": secret, "If-None-Match": etag}, ctxBody); res.Status != http.StatusNotModified {
		t.Fatalf("unchanged: %d %s", res.Status, res.Body)
	}

	// Turn both on in production.
	for _, key := range []string{"new-checkout", "banner"} {
		res := h.do(t, sam, http.MethodGet, fmt.Sprintf("/flags/projects/%s/flags/%s", p.Id, key), nil)
		var f api.Flag
		res.Decode(t, &f)
		prod := f.Environments["production"]
		prod.Enabled = true
		f.Environments["production"] = prod
		res = h.do(t, sam, http.MethodPut, fmt.Sprintf("/flags/projects/%s/flags/%s", p.Id, key),
			map[string]any{"variants": f.Variants, "environments": f.Environments, "version": f.Version})
		if res.Status != http.StatusOK {
			t.Fatalf("turn on %s: %d %s", key, res.Status, res.Body)
		}
	}

	// The key as a bearer token works too, as some providers send it.
	res = ofrep("/new-checkout", map[string]string{"Authorization": "Bearer " + secret}, ctxBody)
	var ev api.EvaluationSuccess
	res.Decode(t, &ev)
	if res.Status != http.StatusOK || ev.Reason != "STATIC" || ev.Value != true || ev.Variant == nil || *ev.Variant != "on" {
		t.Fatalf("on: %d %s", res.Status, res.Body)
	}
	res = ofrep("", map[string]string{"X-API-Key": secret, "If-None-Match": etag}, ctxBody)
	var bulk api.BulkEvaluationSuccess
	res.Decode(t, &bulk)
	if res.Status != http.StatusOK || res.Header.Get("ETag") == etag || len(bulk.Flags) != 2 || bulk.Flags[0].Key != "banner" ||
		!strings.Contains(string(res.Body), `"value":{"colour":"blue","text":"Snow!"}`) {
		t.Fatalf("bulk after change: %d %s", res.Status, res.Body)
	}

	// Errors, in OFREP's shapes.
	res = ofrep("/nothing", nil, ctxBody)
	if res.Status != http.StatusNotFound || !strings.Contains(string(res.Body), `"errorCode":"FLAG_NOT_FOUND"`) {
		t.Fatalf("unknown flag: %d %s", res.Status, res.Body)
	}
	for name, header := range map[string]map[string]string{
		"no key":        {},
		"unknown key":   {"X-API-Key": "tn_0000"},
		"not a key":     {"X-API-Key": "hello"},
		"basic auth":    {"Authorization": "Basic " + secret},
		"a user token?": {"Authorization": "Bearer eyJhbGciOi"},
	} {
		if res := ofrep("/new-checkout", header, ctxBody); res.Status != http.StatusUnauthorized || len(res.Body) != 0 {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	res = ofrep("/new-checkout", nil, map[string]any{"context": "not an object"})
	if res.Status != http.StatusBadRequest || !strings.Contains(string(res.Body), `"errorCode":"INVALID_CONTEXT"`) || !strings.Contains(string(res.Body), `"key":"new-checkout"`) {
		t.Fatalf("bad context: %d %s", res.Status, res.Body)
	}
	res = ofrep("", nil, "{not json")
	if res.Status != http.StatusBadRequest || !strings.Contains(string(res.Body), `"errorCode":"PARSE_ERROR"`) || strings.Contains(string(res.Body), `"key"`) {
		t.Fatalf("bad JSON: %d %s", res.Status, res.Body)
	}

	// A development key sees development's settings: still off.
	dev := h.sdkKey(t, p, "development")
	res = ofrep("/new-checkout", map[string]string{"X-API-Key": dev}, ctxBody)
	if !strings.Contains(string(res.Body), `"reason":"DISABLED"`) {
		t.Fatalf("development: %s", res.Body)
	}
	// The evaluation context is the customer's users' data: never logged.
	if strings.Contains(h.logs.String(), "user-1") || strings.Contains(h.logs.String(), secret) {
		t.Fatalf("logged the context or a key: %s", h.logs)
	}
}

func TestTargeting(t *testing.T) {
	h := newHarness(t)
	p := h.project(t)
	f := h.flag(t, p, checkout())
	h.flag(t, p, map[string]any{"key": "banner", "type": "string", "variants": map[string]any{"a": "Hi"}, "defaultVariant": "a"})
	secret := h.sdkKey(t, p, "production")
	path := fmt.Sprintf("/flags/projects/%s/flags/%s", p.Id, f.Key)

	// Production: our team gets it, 10% of everyone else, the rest not.
	team := map[string]any{"name": "Our team", "conditions": []any{
		map[string]any{"attribute": "email", "operator": "endsWith", "values": []any{"@togglenest.com"}},
	}, "serve": map[string]any{"variant": "on"}}
	prod := map[string]any{"enabled": true, "variant": "off", "rules": []any{team},
		"rollout": []any{map[string]any{"variant": "on", "weight": 100}, map[string]any{"variant": "off", "weight": 900}}}
	envs := map[string]any{"development": map[string]any{"enabled": false, "variant": "on"}, "production": prod}
	res := h.do(t, sam, http.MethodPut, path, map[string]any{"variants": f.Variants, "environments": envs, "version": f.Version})
	if res.Status != http.StatusOK {
		t.Fatalf("save rules: %d %s", res.Status, res.Body)
	}
	var saved api.Flag
	res.Decode(t, &saved)
	got := saved.Environments["production"]
	if got.Rules == nil || len(*got.Rules) != 1 || *(*got.Rules)[0].Name != "Our team" || (*got.Rules)[0].Serve.Variant == nil ||
		got.Rollout == nil || len(*got.Rollout) != 2 || saved.Environments["development"].Rules != nil {
		t.Fatalf("saved = %s", res.Body)
	}
	// It reads back the same.
	res = h.do(t, sam, http.MethodGet, path, nil)
	var again api.Flag
	res.Decode(t, &again)
	before, _ := json.Marshal(saved.Environments)
	after, _ := json.Marshal(again.Environments)
	if string(before) != string(after) {
		t.Fatalf("read back %s", res.Body)
	}

	ofrep := func(path string, ctx map[string]any) servicetest.Response {
		return h.Do(t, servicetest.Request{Method: http.MethodPost, Path: "/flags/ofrep/v1/evaluate/flags" + path,
			Header: map[string]string{"X-API-Key": secret}, Body: map[string]any{"context": ctx}})
	}
	res = ofrep("/new-checkout", map[string]any{"targetingKey": "u1", "email": "sam@togglenest.com"})
	if res.Status != http.StatusOK || !strings.Contains(string(res.Body), `"reason":"TARGETING_MATCH"`) || !strings.Contains(string(res.Body), `"value":true`) {
		t.Fatalf("team: %d %s", res.Status, res.Body)
	}
	res = ofrep("/new-checkout", map[string]any{"targetingKey": "u1", "email": "sam@example.com"})
	if res.Status != http.StatusOK || !strings.Contains(string(res.Body), `"reason":"SPLIT"`) {
		t.Fatalf("everyone else: %d %s", res.Status, res.Body)
	}
	// A rollout without a targetingKey: OFREP's error, so the SDK uses its default.
	res = ofrep("/new-checkout", map[string]any{"email": "sam@example.com"})
	if res.Status != http.StatusBadRequest || !strings.Contains(string(res.Body), `"errorCode":"TARGETING_KEY_MISSING"`) {
		t.Fatalf("no key: %d %s", res.Status, res.Body)
	}
	res = ofrep("", map[string]any{"email": "sam@example.com"})
	var bulk api.BulkEvaluationSuccess
	res.Decode(t, &bulk)
	if res.Status != http.StatusOK || len(bulk.Flags) != 2 || bulk.Flags[1].ErrorCode == nil ||
		*bulk.Flags[1].ErrorCode != "TARGETING_KEY_MISSING" || bulk.Flags[1].Reason != nil || bulk.Flags[0].Reason == nil {
		t.Fatalf("bulk without a key: %d %s", res.Status, res.Body)
	}

	// Bad rules aren't saved.
	bad := map[string]any{"enabled": true, "variant": "off",
		"rollout": []any{map[string]any{"variant": "on", "weight": 100}}}
	envs["production"] = bad
	res = h.do(t, sam, http.MethodPut, path, map[string]any{"variants": f.Variants, "environments": envs, "version": saved.Version})
	if res.Status != http.StatusBadRequest || !strings.Contains(string(res.Body), "environments.production.rollout") {
		t.Fatalf("bad rollout: %d %s", res.Status, res.Body)
	}
	// The context is still never logged (ADR 0007).
	if strings.Contains(h.logs.String(), "togglenest.com") || strings.Contains(h.logs.String(), "example.com") {
		t.Fatalf("logged the context: %s", h.logs)
	}
}

func TestRequestsAreChecked(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name, user, method, path string
		body                     any
		status                   int
		code                     string
	}{
		{"no caller", "", http.MethodGet, "/flags/projects?organisationId=" + samsOrg.String(), nil, http.StatusUnauthorized, "unauthorized"},
		{"no organisation", sam, http.MethodGet, "/flags/projects", nil, http.StatusBadRequest, "validation_failed"},
		{"bad project ID", sam, http.MethodGet, "/flags/projects/not-a-uuid", nil, http.StatusNotFound, "not_found"},
		{"unknown project", sam, http.MethodGet, "/flags/projects/" + uuid.NewString(), nil, http.StatusNotFound, "not_found"},
		{"unknown path", sam, http.MethodGet, "/flags/nothing", nil, http.StatusNotFound, "not_found"},
		{"wrong method", sam, http.MethodPatch, "/flags/projects", nil, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"too large", sam, http.MethodPost, "/flags/projects", `{"name":"` + strings.Repeat("a", httpapi.MaxBodyBytes) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := h.do(t, c.user, c.method, c.path, c.body)
			if res.Status != c.status || res.Code(t) != c.code {
				t.Fatalf("%d %s, want %d %s", res.Status, res.Body, c.status, c.code)
			}
		})
	}
}
