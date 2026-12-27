package httpapi_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/davermorgan/togglenest/libs/go/about"
	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Running a private beta (ADR 0006, ADR 0029), against a real MongoDB.

func (h *harness) batch(t *testing.T, count int, note string) []string {
	t.Helper()
	res := h.do(t, operator, http.MethodPost, "/identity/operator/invite-codes", map[string]any{"count": count, "note": note, "expiresInDays": 7})
	expect(t, "make codes", res, http.StatusCreated, "")
	var b api.InviteCodeBatch
	res.Decode(t, &b)
	codes := make([]string, len(b.Items))
	for i, c := range b.Items {
		codes[i] = c.Code
	}
	return codes
}

func (h *harness) codes(t *testing.T, query string) []api.InviteCode {
	t.Helper()
	res := h.do(t, operator, http.MethodGet, "/identity/invite-codes?limit=100&"+query, nil)
	expect(t, "codes "+query, res, http.StatusOK, "")
	var l api.InviteCodeList
	res.Decode(t, &l)
	return l.Items
}

func TestInviteCodeBatches(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	codes := h.batch(t, 50, " Meetup ")
	seen := map[string]bool{}
	for _, c := range codes {
		seen[c] = true
	}
	if len(seen) != 50 {
		t.Fatalf("%d different codes, want 50", len(seen))
	}
	for _, c := range h.codes(t, "") {
		if !seen[c.Code] || c.Note == nil || *c.Note != "Meetup" || c.ExpiresAt.Sub(c.CreatedAt) != 7*24*time.Hour {
			t.Errorf("code = %+v", c)
		}
	}
	// Each works, and each is recorded.
	h.join(t, sam, "Sam", codes[49])
	var list api.OperatorActionList
	h.do(t, operator, http.MethodGet, "/identity/operator/actions?limit=100", nil).Decode(t, &list)
	if len(list.Items) != 50 {
		t.Errorf("%d actions, want 50", len(list.Items))
	}
	for _, count := range []int{0, 51} {
		expect(t, "a bad count", h.do(t, operator, http.MethodPost, "/identity/operator/invite-codes", map[string]any{"count": count}), http.StatusBadRequest, "validation_failed")
	}
}

func TestRevokingInviteCodes(t *testing.T) {
	clock := time.Now()
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Now: func() time.Time { return clock }})
	codes := h.batch(t, 3, "")
	revoke := func(user, code, reason string) servicetest.Response {
		return h.do(t, user, http.MethodPost, "/identity/operator/invite-codes/revoke", map[string]any{"code": code, "reason": reason})
	}
	expect(t, "as Sam", revoke(sam, codes[0], "x"), http.StatusForbidden, "not_operator")
	expect(t, "without a reason", revoke(operator, codes[0], " "), http.StatusBadRequest, "validation_failed")
	expect(t, "no such code", revoke(operator, "AAAA-AAAA-AAAA", "x"), http.StatusNotFound, "not_found")
	res := revoke(operator, strings.ToLower(codes[0]), "Posted in public")
	expect(t, "revoke", res, http.StatusOK, "")
	var c api.InviteCode
	res.Decode(t, &c)
	if c.Code != codes[0] || c.RevokedAt == nil {
		t.Errorf("revoked = %+v", c)
	}
	expect(t, "again", revoke(operator, codes[0], "x"), http.StatusConflict, "invite_spent")
	join := func(code string) servicetest.Response {
		return h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam", "inviteCode": code})
	}
	expect(t, "join with it", join(codes[0]), http.StatusForbidden, "invite_invalid")
	h.join(t, sam, "Sam", codes[1])
	expect(t, "a used one", revoke(operator, codes[1], "x"), http.StatusConflict, "invite_spent")
	clock = clock.AddDate(0, 0, 8)
	expect(t, "an expired one", revoke(operator, codes[2], "x"), http.StatusConflict, "invite_spent")

	for state, want := range map[string]string{"revoked": codes[0], "used": codes[1], "expired": codes[2], "unused": ""} {
		got := h.codes(t, "state="+state)
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || got[0].Code != want) {
			t.Errorf("%s = %+v", state, got)
		}
		if state == "used" && (got[0].UsedBy == nil || got[0].UsedBy.Id != sam || got[0].UsedBy.DisplayName != "Sam") {
			t.Errorf("used by = %+v", got[0].UsedBy)
		}
	}
	var list api.OperatorActionList
	h.do(t, operator, http.MethodGet, "/identity/operator/actions?limit=1", nil).Decode(t, &list)
	if a := list.Items[0]; a.Action != "invite_code_revoked" || a.Target.Id != codes[0] || a.Reason == nil || *a.Reason != "Posted in public" {
		t.Errorf("action = %+v", a)
	}
	if logs := h.logs.String(); strings.Contains(logs, codes[0]) || strings.Contains(logs, "in public") {
		t.Error("the code or reason is in the logs")
	}
}

func TestWhoJoined(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	joined := func(note string) api.Joined {
		t.Helper()
		res := h.do(t, operator, http.MethodGet, "/identity/operator/joined?note="+url.QueryEscape(note), nil)
		expect(t, "joined", res, http.StatusOK, "")
		var j api.Joined
		res.Decode(t, &j)
		return j
	}
	if j := joined(""); j.Codes != 0 || j.Joined != 0 || len(j.OrganisationIds) != 0 {
		t.Errorf("nobody yet = %+v", j)
	}
	meetup := h.batch(t, 3, "Meetup, May")
	letter := h.batch(t, 2, "newsletter")
	sams := h.join(t, sam, "Sam", meetup[0]).Organisations[0].Id
	alexs := h.join(t, alex, "Alex", letter[0]).Organisations[0].Id
	// Sam's in Alex's team too, but that isn't what Sam made.
	expect(t, "Sam joins Alex's team", h.do(t, sam, http.MethodPost, "/identity/me/organisations", map[string]any{"code": h.teamInvite(t, alex, alexs, "member").Code}), http.StatusOK, "")

	if j := joined(""); j.Codes != 5 || j.Joined != 2 || len(j.OrganisationIds) != 2 {
		t.Errorf("everyone = %+v", j)
	}
	if j := joined("MEETUP"); j.Codes != 3 || j.Joined != 1 || len(j.OrganisationIds) != 1 || j.OrganisationIds[0] != sams {
		t.Errorf("the meetup = %+v, want %s", j, sams)
	}
	if got := h.codes(t, "note=news&state=unused"); len(got) != 1 || got[0].Code != letter[1] {
		t.Errorf("unused newsletter codes = %+v", got)
	}
	// Filters and pages go together.
	res := h.do(t, operator, http.MethodGet, "/identity/invite-codes?note=meetup&limit=2", nil)
	var first, second api.InviteCodeList
	res.Decode(t, &first)
	h.do(t, operator, http.MethodGet, "/identity/invite-codes?note=meetup&limit=2&cursor="+*first.NextCursor, nil).Decode(t, &second)
	if len(first.Items) != 2 || len(second.Items) != 1 || second.NextCursor != nil {
		t.Errorf("pages = %+v, %+v", first, second)
	}
}

func TestDeployment(t *testing.T) {
	h := newHarnessWith(t, accounts.Options{
		SignUp: accounts.ByInvite, MaxMembers: 6, SDKURL: "https://api.example.com/flags",
		About: about.Service{Version: "v1.2.0", Environment: "prod"},
		Links: []accounts.Link{{Name: "Alarms", URL: "https://example.com/alarms"}},
	})
	var d api.Deployment
	h.do(t, operator, http.MethodGet, "/identity/operator/deployment", nil).Decode(t, &d)
	if d.SignUp != "invite" || d.MaxMembers != 6 || *d.SdkUrl != "https://api.example.com/flags" || *d.Environment != "prod" {
		t.Errorf("deployment = %+v", d)
	}
	if s := d.Service; s.Version != "v1.2.0" || s.Commit != nil || s.Telemetry || !s.DatabaseReachable {
		t.Errorf("service = %+v", s)
	}
	if len(d.Links) != 1 || d.Links[0].Name != "Alarms" || d.Links[0].Url != "https://example.com/alarms" {
		t.Errorf("links = %+v", d.Links)
	}
}
