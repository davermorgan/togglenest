package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Inviting teammates (ADR 0028), against a real MongoDB.

func (h *harness) join(t *testing.T, user, name, code string) api.Account {
	t.Helper()
	body := map[string]any{"displayName": name}
	if code != "" {
		body["inviteCode"] = code
	}
	res := h.do(t, user, http.MethodPost, "/identity/me", body)
	if res.Status != http.StatusCreated {
		t.Fatalf("%s joins: %d %s", name, res.Status, res.Body)
	}
	var a api.Account
	res.Decode(t, &a)
	return a
}

func orgPath(org uuid.UUID, rest string) string {
	return fmt.Sprintf("/identity/organisations/%s/%s", org, rest)
}

func (h *harness) teamInvite(t *testing.T, owner string, org uuid.UUID, role string) api.TeamInvite {
	t.Helper()
	res := h.do(t, owner, http.MethodPost, orgPath(org, "invites"), map[string]any{"role": role, "note": "for a teammate"})
	if res.Status != http.StatusCreated {
		t.Fatalf("team invite: %d %s", res.Status, res.Body)
	}
	var i api.TeamInvite
	res.Decode(t, &i)
	return i
}

func (h *harness) members(t *testing.T, user string, org uuid.UUID) []api.Member {
	t.Helper()
	res := h.do(t, user, http.MethodGet, orgPath(org, "members"), nil)
	if res.Status != http.StatusOK {
		t.Fatalf("members: %d %s", res.Status, res.Body)
	}
	var l api.MemberList
	res.Decode(t, &l)
	return l.Items
}

func (h *harness) invites(t *testing.T, user string, org uuid.UUID) []api.TeamInvite {
	t.Helper()
	res := h.do(t, user, http.MethodGet, orgPath(org, "invites"), nil)
	if res.Status != http.StatusOK {
		t.Fatalf("invites: %d %s", res.Status, res.Body)
	}
	var l api.TeamInviteList
	res.Decode(t, &l)
	return l.Items
}

func expect(t *testing.T, what string, res servicetest.Response, status int, code string) {
	t.Helper()
	if res.Status != status || (code != "" && res.Code(t) != code) {
		t.Fatalf("%s: %d %s, want %d %s", what, res.Status, res.Body, status, code)
	}
}

func TestInviteATeammateWhoHasNotJoined(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	inv := h.teamInvite(t, operator, org, "member")
	if waiting := h.invites(t, operator, org); len(waiting) != 1 || waiting[0].Code != inv.Code || *waiting[0].Note != "for a teammate" {
		t.Fatalf("waiting = %+v", waiting)
	}

	// The team invite is Sam's way in to Togglenest, and to the team, which
	// stays first after joining.
	joined := h.join(t, sam, "Sam", strings.ToLower(inv.Code))
	res := h.do(t, sam, http.MethodGet, "/identity/me", nil)
	var me api.Account
	res.Decode(t, &me)
	for _, a := range []api.Account{joined, me} {
		if len(a.Organisations) != 2 || a.Organisations[0].Id != org || a.Organisations[0].Name != "Ops" || a.Organisations[0].Role != "member" ||
			a.Organisations[1].Name != "Sam" || a.Organisations[1].Role != "owner" {
			t.Fatalf("Sam's organisations = %+v", a.Organisations)
		}
	}
	// flags asks this.
	expect(t, "membership", h.do(t, sam, http.MethodGet, orgPath(org, "membership"), nil), http.StatusOK, "")

	ms := h.members(t, sam, org)
	if len(ms) != 2 || ms[0].DisplayName != "Ops" || ms[0].You || ms[1].DisplayName != "Sam" || !ms[1].You || ms[1].Role != "member" {
		t.Fatalf("members = %+v", ms)
	}
	if body := h.do(t, sam, http.MethodGet, orgPath(org, "members"), nil).Body; strings.Contains(string(body), operator) {
		t.Errorf("members show each other's sub: %s", body)
	}

	// The invite is used up, and gone.
	expect(t, "reused", h.do(t, alex, http.MethodPost, "/identity/me", map[string]any{"displayName": "Alex", "inviteCode": inv.Code}), http.StatusForbidden, "invite_invalid")
	if waiting := h.invites(t, operator, org); len(waiting) != 0 {
		t.Fatalf("still waiting: %+v", waiting)
	}
}

func TestAcceptATeamInvite(t *testing.T) {
	h := newHarness(t, accounts.Open)
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	inv := h.teamInvite(t, operator, org, "owner")
	accept := func(user, code string) servicetest.Response {
		return h.do(t, user, http.MethodPost, "/identity/me/organisations", map[string]any{"code": code})
	}

	expect(t, "before joining", accept(sam, inv.Code), http.StatusNotFound, "not_joined")
	h.join(t, sam, "Sam", "")
	expect(t, "made up", accept(sam, "NOPE-NOPE-NOPE"), http.StatusForbidden, "invite_invalid")
	expect(t, "already in it", accept(operator, inv.Code), http.StatusConflict, "already_member")
	// That didn't use it up.
	res := accept(sam, inv.Code)
	expect(t, "accept", res, http.StatusOK, "")
	var o api.AccountOrganisation
	res.Decode(t, &o)
	if o.Id != org || o.Name != "Ops" || o.Role != "owner" {
		t.Fatalf("joined %+v", o)
	}
	expect(t, "used", accept(sam, inv.Code), http.StatusForbidden, "invite_invalid")
	if !strings.Contains(h.logs.String(), `"change":"joined"`) || strings.Contains(h.logs.String(), strings.ReplaceAll(inv.Code, "-", "")) {
		t.Errorf("logs: %s", h.logs)
	}

	// Withdrawn invites don't work.
	inv = h.teamInvite(t, sam, org, "member")
	path := orgPath(org, "invites/"+inv.Id.String())
	expect(t, "withdraw", h.do(t, operator, http.MethodDelete, path, nil), http.StatusNoContent, "")
	expect(t, "withdraw again", h.do(t, operator, http.MethodDelete, path, nil), http.StatusNotFound, "not_found")
	h.join(t, alex, "Alex", "")
	expect(t, "withdrawn", accept(alex, inv.Code), http.StatusForbidden, "invite_invalid")
}

func TestRolesAndLeaving(t *testing.T) {
	h := newHarness(t, accounts.Open)
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	h.join(t, sam, "Sam", h.teamInvite(t, operator, org, "member").Code)
	h.join(t, alex, "Alex", "")
	ms := h.members(t, operator, org)
	ops, samID := orgPath(org, "members/"+ms[0].Id), orgPath(org, "members/"+ms[1].Id)
	role := func(user, path, r string) servicetest.Response {
		return h.do(t, user, http.MethodPut, path, map[string]any{"role": r})
	}

	// Sam is only a member; Alex isn't in it.
	for user, want := range map[string]struct {
		status int
		code   string
	}{sam: {http.StatusForbidden, "not_owner"}, alex: {http.StatusNotFound, "not_member"}} {
		expect(t, "role", role(user, samID, "owner"), want.status, want.code)
		expect(t, "remove", h.do(t, user, http.MethodDelete, ops, nil), want.status, want.code)
		expect(t, "invite", h.do(t, user, http.MethodPost, orgPath(org, "invites"), map[string]any{"role": "owner"}), want.status, want.code)
		expect(t, "invites", h.do(t, user, http.MethodGet, orgPath(org, "invites"), nil), want.status, want.code)
		expect(t, "withdraw", h.do(t, user, http.MethodDelete, orgPath(org, "invites/"+uuid.NewString()), nil), want.status, want.code)
	}
	expect(t, "stranger's list", h.do(t, alex, http.MethodGet, orgPath(org, "members"), nil), http.StatusNotFound, "not_member")
	expect(t, "nobody", role(operator, orgPath(org, "members/"+strings.Repeat("0", 24)), "owner"), http.StatusNotFound, "not_member")
	expect(t, "not an ID", role(operator, orgPath(org, "members/x"), "owner"), http.StatusNotFound, "")
	expect(t, "not a role", role(operator, samID, "admin"), http.StatusBadRequest, "validation_failed")

	// The only owner has to stay one.
	expect(t, "last owner steps down", role(operator, ops, "member"), http.StatusConflict, "last_owner")
	expect(t, "last owner leaves", h.do(t, operator, http.MethodDelete, ops, nil), http.StatusConflict, "last_owner")

	// Once Sam's an owner, Ops can go. The invites Ops could see go too.
	res := role(operator, samID, "owner")
	expect(t, "promote", res, http.StatusOK, "")
	var m api.Member
	res.Decode(t, &m)
	if m.Role != "owner" || m.DisplayName != "Sam" || m.You {
		t.Fatalf("promoted = %+v", m)
	}
	h.teamInvite(t, operator, org, "member")
	expect(t, "leave", h.do(t, operator, http.MethodDelete, ops, nil), http.StatusNoContent, "")
	expect(t, "after leaving", h.do(t, operator, http.MethodGet, orgPath(org, "membership"), nil), http.StatusNotFound, "not_member")
	if waiting := h.invites(t, sam, org); len(waiting) != 0 {
		t.Fatalf("invites outlived the owner who left: %+v", waiting)
	}

	// Removing a member leaves waiting invites alone: members can't see them.
	h.teamInvite(t, sam, org, "member")
	expect(t, "alex accepts", h.do(t, alex, http.MethodPost, "/identity/me/organisations", map[string]any{"code": h.teamInvite(t, sam, org, "member").Code}), http.StatusOK, "")
	expect(t, "remove alex", h.do(t, sam, http.MethodDelete, orgPath(org, "members/"+h.members(t, sam, org)[1].Id), nil), http.StatusNoContent, "")
	if waiting := h.invites(t, sam, org); len(waiting) != 1 {
		t.Fatalf("waiting = %+v", waiting)
	}
}

func TestTeamLimits(t *testing.T) {
	h := newHarness(t, accounts.Open)
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	codes := make([]string, accounts.MaxTeamInvites)
	for i := range codes {
		codes[i] = h.teamInvite(t, operator, org, "member").Code
	}
	expect(t, "one invite too many", h.do(t, operator, http.MethodPost, orgPath(org, "invites"), map[string]any{"role": "member"}), http.StatusConflict, "too_many_invites")

}

// The hosted beta's limit: an owner and five people they invited.
func TestMaxMembers(t *testing.T) {
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.Open, MaxMembers: 6})
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	invite := func() servicetest.Response {
		return h.do(t, operator, http.MethodPost, orgPath(org, "invites"), map[string]any{"role": "member"})
	}
	codes := make([]string, 5)
	for i := range codes {
		codes[i] = h.teamInvite(t, operator, org, "member").Code
	}
	expect(t, "a sixth invite", invite(), http.StatusConflict, "organisation_full")
	h.join(t, sam, "Sam", codes[0])
	expect(t, "still five invited", invite(), http.StatusConflict, "organisation_full")
	// Removing someone makes room.
	expect(t, "remove", h.do(t, operator, http.MethodDelete, orgPath(org, "members/"+h.members(t, operator, org)[1].Id), nil), http.StatusNoContent, "")
	h.teamInvite(t, operator, org, "member")
}

// Lowering the limit leaves more invites waiting than there's room for.
func TestTheLastPlaceGoesToOnePerson(t *testing.T) {
	h := newHarness(t, accounts.Open)
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	codes := []string{h.teamInvite(t, operator, org, "member").Code, h.teamInvite(t, operator, org, "member").Code, h.teamInvite(t, operator, org, "member").Code}
	h = h.with(t, accounts.Options{SignUp: accounts.Open, MaxMembers: 2})
	var wg sync.WaitGroup
	got := make([]servicetest.Response, 2)
	for i := range got {
		wg.Go(func() {
			got[i] = h.do(t, fmt.Sprintf("last-%d", i), http.MethodPost, "/identity/me", map[string]any{"displayName": "Last", "inviteCode": codes[i]})
		})
	}
	wg.Wait()
	if got[0].Status > got[1].Status {
		got[0], got[1] = got[1], got[0]
	}
	expect(t, "gets the last place", got[0], http.StatusCreated, "")
	expect(t, "too late", got[1], http.StatusConflict, "organisation_full")
	h.join(t, sam, "Sam", "")
	expect(t, "full", h.do(t, sam, http.MethodPost, "/identity/me/organisations", map[string]any{"code": codes[2]}), http.StatusConflict, "organisation_full")
	if n := len(h.members(t, operator, org)); n != 2 {
		t.Errorf("%d members", n)
	}
}

func TestTwoOwnersCannotBothLeave(t *testing.T) {
	h := newHarness(t, accounts.Open)
	org := h.join(t, operator, "Ops", "").Organisations[0].Id
	h.join(t, sam, "Sam", h.teamInvite(t, operator, org, "owner").Code)
	ms := h.members(t, sam, org)
	var wg sync.WaitGroup
	got := make([]int, 2)
	for i, user := range []string{operator, sam} {
		wg.Go(func() {
			got[i] = h.do(t, user, http.MethodDelete, orgPath(org, "members/"+ms[i].Id), nil).Status
		})
	}
	wg.Wait()
	if got[0]+got[1] != http.StatusNoContent+http.StatusConflict {
		t.Fatalf("both leaving: %v", got)
	}
}
