package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
	"github.com/davermorgan/togglenest/services/identity/internal/httpapi"
	"github.com/davermorgan/togglenest/services/identity/internal/store"
)

// Integration tests (ADR 0011): every operation through the real handler and
// middleware, against a real MongoDB, with every response checked against
// the spec.

var mongoClient *mongo.Client

func TestMain(m *testing.M) { os.Exit(servicetest.Mongo(m, &mongoClient)) }

const (
	operator = "00000000-0000-4000-8000-000000000001"
	sam      = "00000000-0000-4000-8000-000000000002"
	alex     = "google-oauth2|108234567890"
)

type harness struct {
	*servicetest.Client
	logs *bytes.Buffer
	db   string
}

func newHarness(t *testing.T, signUp accounts.SignUp) *harness {
	t.Helper()
	return newHarnessWith(t, accounts.Options{SignUp: signUp})
}

func newHarnessWith(t *testing.T, opts accounts.Options) *harness {
	t.Helper()
	return serve(t, servicetest.Database(t, mongoClient), opts)
}

// with is the same deployment, restarted with other options.
func (h *harness) with(t *testing.T, opts accounts.Options) *harness {
	t.Helper()
	return serve(t, h.db, opts)
}

func serve(t *testing.T, db string, opts accounts.Options) *harness {
	t.Helper()
	opts.Operators = []string{operator}
	st := store.New(mongoClient, db)
	if err := st.EnsureIndexes(context.Background()); err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	svc := accounts.NewService(st, opts)
	h, err := httpapi.NewHandler(svc, telemetry.NewLogger(logs, slog.LevelDebug))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	return &harness{Client: servicetest.NewClient(t, h, doc), logs: logs, db: db}
}

func (h *harness) do(t *testing.T, user, method, path string, body any) servicetest.Response {
	t.Helper()
	return h.Do(t, servicetest.Request{User: user, Method: method, Path: path, Body: body})
}

func (h *harness) invite(t *testing.T) api.InviteCode {
	t.Helper()
	res := h.do(t, operator, http.MethodPost, "/identity/invite-codes", map[string]any{"note": "for a friend"})
	if res.Status != http.StatusCreated {
		t.Fatalf("invite: %d %s", res.Status, res.Body)
	}
	var c api.InviteCode
	res.Decode(t, &c)
	return c
}

func TestJoinWithAnInviteCode(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)

	// Signed in, but not joined yet.
	if res := h.do(t, sam, http.MethodGet, "/identity/me", nil); res.Status != http.StatusNotFound || res.Code(t) != "not_joined" {
		t.Fatalf("before joining: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam"}); res.Status != http.StatusForbidden || res.Code(t) != "invite_required" {
		t.Fatalf("without a code: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam", "inviteCode": "NOPE-NOPE-NOPE"}); res.Status != http.StatusForbidden || res.Code(t) != "invite_invalid" {
		t.Fatalf("with a made-up code: %d %s", res.Status, res.Body)
	}

	code := h.invite(t)
	res := h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam", "organisationName": "Sam's team", "inviteCode": strings.ToLower(code.Code)})
	if res.Status != http.StatusCreated || res.Header.Get("Location") != "/identity/me" {
		t.Fatalf("join: %d %s", res.Status, res.Body)
	}
	var a api.Account
	res.Decode(t, &a)
	if a.Id != sam || a.DisplayName != "Sam" || a.Operator || len(a.Organisations) != 1 ||
		a.Organisations[0].Name != "Sam's team" || a.Organisations[0].Role != api.Role("owner") {
		t.Fatalf("account = %+v", a)
	}

	res = h.do(t, sam, http.MethodGet, "/identity/me", nil)
	var me api.Account
	res.Decode(t, &me)
	if res.Status != http.StatusOK || me.Id != sam || len(me.Organisations) != 1 || me.Organisations[0].Id != a.Organisations[0].Id {
		t.Fatalf("me: %d %s", res.Status, res.Body)
	}

	// Joining again is refused, and the code is used up for anyone else.
	if res := h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam", "inviteCode": code.Code}); res.Status != http.StatusConflict || res.Code(t) != "already_joined" {
		t.Fatalf("join again: %d %s", res.Status, res.Body)
	}
	if res := h.do(t, alex, http.MethodPost, "/identity/me", map[string]any{"displayName": "Alex", "inviteCode": code.Code}); res.Status != http.StatusForbidden || res.Code(t) != "invite_invalid" {
		t.Fatalf("reused code: %d %s", res.Status, res.Body)
	}
	// Nothing was left half-made by the refused join.
	if res := h.do(t, alex, http.MethodGet, "/identity/me", nil); res.Status != http.StatusNotFound {
		t.Fatalf("alex after refused join: %d %s", res.Status, res.Body)
	}
	// The operator sees the code as used.
	res = h.do(t, operator, http.MethodGet, "/identity/invite-codes", nil)
	var list api.InviteCodeList
	res.Decode(t, &list)
	if len(list.Items) != 1 || list.Items[0].UsedAt == nil || list.Items[0].Note == nil || *list.Items[0].Note != "for a friend" {
		t.Fatalf("codes = %s", res.Body)
	}
	if !strings.Contains(h.logs.String(), `"msg":"joined"`) {
		t.Errorf("no log line for joining: %s", h.logs)
	}
}

func TestOperatorsAndOpenSignUp(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	res := h.do(t, operator, http.MethodPost, "/identity/me", map[string]any{"displayName": "Ops"})
	var a api.Account
	res.Decode(t, &a)
	if res.Status != http.StatusCreated || !a.Operator || a.Organisations[0].Name != "Ops" {
		t.Fatalf("operator joins: %d %s", res.Status, res.Body)
	}

	open := newHarness(t, accounts.Open)
	if res := open.do(t, alex, http.MethodPost, "/identity/me", map[string]any{"displayName": "Alex"}); res.Status != http.StatusCreated {
		t.Fatalf("open sign-up: %d %s", res.Status, res.Body)
	}
}

func TestMembership(t *testing.T) {
	h := newHarness(t, accounts.Open)
	res := h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam"})
	var a api.Account
	res.Decode(t, &a)
	org := a.Organisations[0].Id

	res = h.do(t, sam, http.MethodGet, fmt.Sprintf("/identity/organisations/%s/membership", org), nil)
	var m api.Membership
	res.Decode(t, &m)
	if res.Status != http.StatusOK || m.OrganisationId != org || m.AccountId != sam || m.Role != "owner" {
		t.Fatalf("membership: %d %s", res.Status, res.Body)
	}
	// Someone else's organisation, or one that doesn't exist, looks the same.
	for _, c := range []struct{ user, org string }{{alex, org.String()}, {sam, uuid.NewString()}, {sam, "not-a-uuid"}} {
		res := h.do(t, c.user, http.MethodGet, "/identity/organisations/"+c.org+"/membership", nil)
		if res.Status != http.StatusNotFound {
			t.Errorf("%s in %s: %d %s", c.user, c.org, res.Status, res.Body)
		}
	}
}

func TestInviteCodesAreForOperators(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	for _, c := range []struct{ method, path string }{{http.MethodGet, "/identity/invite-codes"}, {http.MethodPost, "/identity/invite-codes"}} {
		res := h.do(t, sam, c.method, c.path, map[string]any{})
		if c.method == http.MethodGet {
			res = h.do(t, sam, c.method, c.path, nil)
		}
		if res.Status != http.StatusForbidden || res.Code(t) != "not_operator" {
			t.Errorf("%s %s: %d %s", c.method, c.path, res.Status, res.Body)
		}
	}
}

func TestInviteCodePages(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	made := map[string]bool{}
	for range 5 {
		made[h.invite(t).Code] = true
	}
	seen := map[string]bool{}
	path := "/identity/invite-codes?limit=2"
	for pages := 0; ; pages++ {
		res := h.do(t, operator, http.MethodGet, path, nil)
		var list api.InviteCodeList
		res.Decode(t, &list)
		for _, c := range list.Items {
			seen[c.Code] = true
		}
		if list.NextCursor == nil {
			if pages != 2 {
				t.Errorf("%d pages, want 3", pages+1)
			}
			break
		}
		path = "/identity/invite-codes?limit=2&cursor=" + *list.NextCursor
	}
	if len(seen) != len(made) {
		t.Fatalf("saw %d codes, made %d", len(seen), len(made))
	}
	if res := h.do(t, operator, http.MethodGet, "/identity/invite-codes?cursor=nonsense", nil); res.Status != http.StatusBadRequest || res.Code(t) != "validation_failed" {
		t.Fatalf("bad cursor: %d %s", res.Status, res.Body)
	}
}

func TestRequestsAreChecked(t *testing.T) {
	h := newHarness(t, accounts.Open)
	cases := []struct {
		name   string
		user   string
		method string
		path   string
		body   any
		status int
		code   string
	}{
		{"no caller", "", http.MethodGet, "/identity/me", nil, http.StatusUnauthorized, "unauthorized"},
		{"empty name", sam, http.MethodPost, "/identity/me", map[string]any{"displayName": ""}, http.StatusBadRequest, "validation_failed"},
		{"unknown field", sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam", "admin": true}, http.StatusBadRequest, "validation_failed"},
		{"not JSON", sam, http.MethodPost, "/identity/me", "{", http.StatusBadRequest, "validation_failed"},
		{"no body", sam, http.MethodPost, "/identity/me", nil, http.StatusBadRequest, "validation_failed"},
		{"too long", operator, http.MethodPost, "/identity/invite-codes", map[string]any{"expiresInDays": 365}, http.StatusBadRequest, "validation_failed"},
		{"too large", sam, http.MethodPost, "/identity/me", `{"displayName":"` + strings.Repeat("a", httpapi.MaxBodyBytes) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
		{"unknown path", sam, http.MethodGet, "/identity/nothing", nil, http.StatusNotFound, "not_found"},
		{"wrong method", sam, http.MethodDelete, "/identity/me", nil, http.StatusMethodNotAllowed, "method_not_allowed"},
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
