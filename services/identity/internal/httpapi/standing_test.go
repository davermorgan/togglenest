package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Suspending and removing (ADR 0030), against a real MongoDB. The flags
// service's part is a fake: its own tests cover it.

type fakeProjects struct {
	fail    error
	removed []uuid.UUID
	reasons []string
	// during is called while it removes something.
	during func()
}

func (f *fakeProjects) Remove(_ context.Context, id uuid.UUID, reason string) error {
	if f.during != nil {
		f.during()
	}
	if f.fail != nil {
		return f.fail
	}
	f.removed, f.reasons = append(f.removed, id), append(f.reasons, reason)
	return nil
}

func (h *harness) operate(t *testing.T, path string, body map[string]any) servicetest.Response {
	t.Helper()
	return h.do(t, operator, http.MethodPost, "/identity/operator/"+path, body)
}

func (h *harness) actionNames(t *testing.T) []string {
	t.Helper()
	var l api.OperatorActionList
	h.do(t, operator, http.MethodGet, "/identity/operator/actions?limit=100", nil).Decode(t, &l)
	names := []string{}
	for _, a := range l.Items {
		if a.Action != "invite_code_created" {
			names = append(names, a.Action)
		}
	}
	return names
}

func (h *harness) me(t *testing.T, user string) api.Account {
	t.Helper()
	res := h.do(t, user, http.MethodGet, "/identity/me", nil)
	expect(t, "me", res, http.StatusOK, "")
	var a api.Account
	res.Decode(t, &a)
	return a
}

func TestSuspendingAnAccount(t *testing.T) {
	clock := time.Now()
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Now: func() time.Time { return clock }})
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id
	membership := "/identity/organisations/" + org.String() + "/membership"
	until := clock.Add(48 * time.Hour)
	expect(t, "suspend", h.operate(t, "account/suspend", map[string]any{"id": sam, "reason": " Spamming ", "until": until}), http.StatusOK, "")

	// Everything's refused, but they can find out why.
	for _, path := range []string{membership, "/identity/organisations/" + org.String() + "/members", "/identity/operator"} {
		expect(t, path, h.do(t, sam, http.MethodGet, path, nil), http.StatusForbidden, "account_suspended")
	}
	expect(t, "leave", h.do(t, sam, http.MethodDelete, "/identity/organisations/"+org.String()+"/members/0123456789abcdef01234567", nil), http.StatusForbidden, "account_suspended")
	if a := h.me(t, sam); a.Suspended == nil || *a.Suspended.Reason != "Spamming" || !a.Suspended.Until.Equal(until.Truncate(time.Millisecond)) || len(a.Organisations) != 1 || a.Organisations[0].Suspended != nil {
		t.Errorf("me = %+v", a)
	}

	// Changed to have no end, then lifted.
	expect(t, "suspend again", h.operate(t, "account/suspend", map[string]any{"id": sam, "reason": "Still"}), http.StatusOK, "")
	clock = clock.AddDate(1, 0, 0)
	expect(t, "a year on", h.do(t, sam, http.MethodGet, membership, nil), http.StatusForbidden, "account_suspended")
	expect(t, "lift", h.operate(t, "account/lift", map[string]any{"id": sam, "reason": "Sorted"}), http.StatusOK, "")
	expect(t, "once lifted", h.do(t, sam, http.MethodGet, membership, nil), http.StatusOK, "")
	expect(t, "lift again", h.operate(t, "account/lift", map[string]any{"id": sam, "reason": "x"}), http.StatusConflict, "not_suspended")

	// One that ends by itself.
	expect(t, "for a day", h.operate(t, "account/suspend", map[string]any{"id": sam, "reason": "x", "until": clock.Add(24 * time.Hour)}), http.StatusOK, "")
	clock = clock.Add(25 * time.Hour)
	expect(t, "the next day", h.do(t, sam, http.MethodGet, membership, nil), http.StatusOK, "")
	if a := h.me(t, sam); a.Suspended != nil {
		t.Errorf("still shown as suspended: %+v", a.Suspended)
	}
	expect(t, "nothing to lift", h.operate(t, "account/lift", map[string]any{"id": sam, "reason": "x"}), http.StatusConflict, "not_suspended")

	if got := strings.Join(h.actionNames(t), " "); got != "account_suspended account_lifted account_suspended account_suspended" {
		t.Errorf("recorded %q", got)
	}
	if strings.Contains(h.logs.String(), "Spamming") {
		t.Error("the reason is in the logs")
	}
}

func TestSuspendingAnOrganisation(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id
	h.join(t, alex, "Alex", h.teamInvite(t, sam, org, "member").Code)
	waiting := h.teamInvite(t, sam, org, "member")
	base := "/identity/organisations/" + org.String()
	var ms api.MemberList
	h.do(t, sam, http.MethodGet, base+"/members", nil).Decode(t, &ms)
	alexsID := ms.Items[1].Id

	expect(t, "suspend", h.operate(t, "organisations/"+org.String()+"/suspend", map[string]any{"reason": "Unpaid"}), http.StatusOK, "")
	res := h.do(t, sam, http.MethodGet, base+"/membership", nil)
	expect(t, "membership", res, http.StatusOK, "")
	var m api.Membership
	res.Decode(t, &m)
	if m.OrganisationSuspended == nil || !*m.OrganisationSuspended {
		t.Errorf("membership = %+v", m)
	}
	if o := h.me(t, sam).Organisations[0]; o.Suspended == nil || *o.Suspended.Reason != "Unpaid" {
		t.Errorf("organisation = %+v", o)
	}
	// Looking is fine; changing isn't.
	expect(t, "members", h.do(t, sam, http.MethodGet, base+"/members", nil), http.StatusOK, "")
	const no = "organisation_suspended"
	expect(t, "invite", h.do(t, sam, http.MethodPost, base+"/invites", map[string]any{"role": "member"}), http.StatusForbidden, no)
	expect(t, "change a role", h.do(t, sam, http.MethodPut, base+"/members/"+alexsID, map[string]any{"role": "owner"}), http.StatusForbidden, no)
	expect(t, "remove Alex", h.do(t, sam, http.MethodDelete, base+"/members/"+alexsID, nil), http.StatusForbidden, no)
	expect(t, "join it", h.do(t, "newcomer", http.MethodPost, "/identity/me", map[string]any{"displayName": "New", "inviteCode": waiting.Code}), http.StatusForbidden, no)
	expect(t, "as a member", h.do(t, alex, http.MethodPost, base+"/invites", map[string]any{"role": "member"}), http.StatusForbidden, "not_owner")
	// An invite that couldn't be used wasn't used up.
	var is api.TeamInviteList
	h.do(t, sam, http.MethodGet, base+"/invites", nil).Decode(t, &is)
	if len(is.Items) != 1 {
		t.Errorf("invites = %+v", is)
	}
	expect(t, "withdraw it", h.do(t, sam, http.MethodDelete, base+"/invites/"+waiting.Id.String(), nil), http.StatusNoContent, "")
	expect(t, "Alex leaves", h.do(t, alex, http.MethodDelete, base+"/members/"+alexsID, nil), http.StatusNoContent, "")

	expect(t, "lift", h.operate(t, "organisations/"+org.String()+"/lift", map[string]any{"reason": "Paid"}), http.StatusOK, "")
	expect(t, "lift again", h.operate(t, "organisations/"+org.String()+"/lift", map[string]any{"reason": "x"}), http.StatusConflict, "not_suspended")
	expect(t, "invite once lifted", h.do(t, sam, http.MethodPost, base+"/invites", map[string]any{"role": "member"}), http.StatusCreated, "")
}

func TestWhatCannotBeStopped(t *testing.T) {
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Projects: &fakeProjects{}})
	h.join(t, operator, "Ops", "")
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id.String()
	past := time.Now().Add(-time.Hour)
	nobody := uuid.NewString()
	for _, c := range []struct {
		path   string
		body   map[string]any
		status int
		code   string
	}{
		{"account/suspend", map[string]any{"id": operator, "reason": "x"}, http.StatusConflict, "is_operator"},
		{"account/remove", map[string]any{"id": operator, "reason": "x"}, http.StatusConflict, "is_operator"},
		{"account/lift", map[string]any{"id": operator, "reason": "x"}, http.StatusConflict, "is_operator"},
		{"account/suspend", map[string]any{"id": sam, "reason": "x", "until": past}, http.StatusBadRequest, "validation_failed"},
		{"account/suspend", map[string]any{"id": sam, "reason": " "}, http.StatusBadRequest, "validation_failed"},
		{"account/suspend", map[string]any{"id": "nobody", "reason": "x"}, http.StatusNotFound, "not_joined"},
		{"account/lift", map[string]any{"id": "nobody", "reason": "x"}, http.StatusNotFound, "not_joined"},
		{"account/remove", map[string]any{"id": "nobody", "reason": "x"}, http.StatusNotFound, "not_joined"},
		{"organisations/" + org + "/suspend", map[string]any{"reason": "x", "until": past}, http.StatusBadRequest, "validation_failed"},
		{"organisations/" + nobody + "/suspend", map[string]any{"reason": "x"}, http.StatusNotFound, "not_member"},
		{"organisations/" + nobody + "/lift", map[string]any{"reason": "x"}, http.StatusNotFound, "not_member"},
		{"organisations/" + nobody + "/remove", map[string]any{"reason": "x"}, http.StatusNotFound, "not_member"},
	} {
		expect(t, c.path, h.operate(t, c.path, c.body), c.status, c.code)
	}
	for _, path := range []string{"account/suspend", "account/lift", "account/remove"} {
		expect(t, path+" as Sam", h.do(t, sam, http.MethodPost, "/identity/operator/"+path, map[string]any{"id": sam, "reason": "x"}), http.StatusForbidden, "not_operator")
	}
	for _, what := range []string{"suspend", "lift", "remove"} {
		expect(t, what+" as Sam", h.do(t, sam, http.MethodPost, "/identity/operator/organisations/"+org+"/"+what, map[string]any{"reason": "x"}), http.StatusForbidden, "not_operator")
	}
	if got := h.actionNames(t); len(got) != 0 {
		t.Errorf("recorded %v", got)
	}
}

func TestRemovingAnOrganisation(t *testing.T) {
	flags := &fakeProjects{fail: errors.New("flags is down")}
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Projects: flags})
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id
	h.join(t, alex, "Alex", h.teamInvite(t, sam, org, "member").Code)
	waiting := h.teamInvite(t, sam, org, "member")
	path := "organisations/" + org.String() + "/remove"

	// It fails part of the way: nothing's lost, and nothing can be added.
	expect(t, "while flags is down", h.operate(t, path, map[string]any{"reason": "Closed"}), http.StatusServiceUnavailable, "removal_unfinished")
	res := h.do(t, operator, http.MethodGet, "/identity/operator/organisations/"+org.String(), nil)
	var found api.FoundOrganisationDetail
	res.Decode(t, &found)
	if found.Removing == nil || !*found.Removing || found.Suspended == nil || len(found.Members) != 2 {
		t.Errorf("half removed = %+v", found)
	}
	expect(t, "join it meanwhile", h.do(t, "newcomer", http.MethodPost, "/identity/me", map[string]any{"displayName": "New", "inviteCode": waiting.Code}), http.StatusForbidden, "organisation_suspended")

	flags.fail = nil
	expect(t, "again", h.operate(t, path, map[string]any{"reason": " Closed "}), http.StatusNoContent, "")
	if len(flags.removed) != 1 || flags.removed[0] != org || flags.reasons[0] != "Closed" {
		t.Errorf("flags was asked to remove %v, %q", flags.removed, flags.reasons)
	}
	expect(t, "once it's gone", h.operate(t, path, map[string]any{"reason": "x"}), http.StatusNotFound, "not_member")
	expect(t, "Sam's membership", h.do(t, sam, http.MethodGet, "/identity/organisations/"+org.String()+"/membership", nil), http.StatusNotFound, "not_member")
	if a := h.me(t, sam); len(a.Organisations) != 0 {
		t.Errorf("Sam's = %+v", a.Organisations)
	}
	if a := h.me(t, alex); len(a.Organisations) != 1 {
		t.Errorf("Alex's = %+v", a.Organisations)
	}
	expect(t, "the invite", h.do(t, "newcomer", http.MethodPost, "/identity/me", map[string]any{"displayName": "New", "inviteCode": waiting.Code}), http.StatusForbidden, "invite_invalid")
	if got := strings.Join(h.actionNames(t), " "); got != "organisation_removed" {
		t.Errorf("recorded %q", got)
	}
}

func TestRemovingAnAccount(t *testing.T) {
	flags := &fakeProjects{}
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Projects: flags})
	own := h.join(t, sam, "Sam", h.batch(t, 1, "for Sam")[0]).Organisations[0].Id
	team := h.join(t, alex, "Alex", h.invite(t).Code).Organisations[0].Id
	expect(t, "Sam joins Alex's team", h.do(t, sam, http.MethodPost, "/identity/me/organisations", map[string]any{"code": h.teamInvite(t, alex, team, "owner").Code}), http.StatusOK, "")
	copied := h.teamInvite(t, sam, team, "member")
	remove := func(who string) servicetest.Response {
		return h.operate(t, "account/remove", map[string]any{"id": who, "reason": "Asked to be forgotten"})
	}

	flags.fail = errors.New("flags is down")
	expect(t, "while flags is down", remove(sam), http.StatusServiceUnavailable, "removal_unfinished")
	if a := h.me(t, sam); a.Suspended == nil || a.Suspended.Reason != nil {
		t.Errorf("half removed = %+v", a)
	}
	flags.fail = nil
	expect(t, "Sam", remove(sam), http.StatusNoContent, "")
	if len(flags.removed) != 1 || flags.removed[0] != own {
		t.Errorf("flags was asked to remove %v, want only %s", flags.removed, own)
	}
	expect(t, "me", h.do(t, sam, http.MethodGet, "/identity/me", nil), http.StatusNotFound, "not_joined")
	expect(t, "again", remove(sam), http.StatusNotFound, "not_joined")
	var ms api.MemberList
	h.do(t, alex, http.MethodGet, "/identity/organisations/"+team.String()+"/members", nil).Decode(t, &ms)
	if len(ms.Items) != 1 || ms.Items[0].DisplayName != "Alex" {
		t.Errorf("the team = %+v", ms.Items)
	}
	expect(t, "an invite Sam copied", h.do(t, sam, http.MethodPost, "/identity/me", map[string]any{"displayName": "Sam", "inviteCode": copied.Code}), http.StatusForbidden, "invite_invalid")
	if got := strings.Join(h.actionNames(t), " "); got != "organisation_removed account_removed" {
		t.Errorf("recorded %q", got)
	}

	// Nothing says who Sam was, but the record's ID.
	db := mongoClient.Database(h.db)
	names, err := db.ListCollectionNames(t.Context(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range names {
		cur, err := db.Collection(c).Find(t.Context(), bson.M{})
		if err != nil {
			t.Fatal(err)
		}
		for cur.Next(t.Context()) {
			doc := cur.Current.String()
			if strings.Contains(doc, "Sam") || c != "operatorActions" && strings.Contains(doc, sam) {
				t.Errorf("%s still has %s", c, doc)
			}
		}
	}
}

func TestRemovingATeamsOnlyOwner(t *testing.T) {
	flags := &fakeProjects{}
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Projects: flags})
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id
	h.join(t, alex, "Alex", h.teamInvite(t, sam, org, "member").Code)
	remove := func() servicetest.Response {
		return h.operate(t, "account/remove", map[string]any{"id": sam, "reason": "x"})
	}
	expect(t, "remove Sam", remove(), http.StatusConflict, "last_owner")
	if a := h.me(t, sam); a.Suspended != nil || len(flags.removed) != 0 {
		t.Errorf("something changed: %+v, %v", a, flags.removed)
	}
	// Someone who joins as it happens keeps their team.
	var ms api.MemberList
	h.do(t, sam, http.MethodGet, "/identity/organisations/"+org.String()+"/members", nil).Decode(t, &ms)
	expect(t, "Alex leaves", h.do(t, alex, http.MethodDelete, "/identity/organisations/"+org.String()+"/members/"+ms.Items[1].Id, nil), http.StatusNoContent, "")
	code := h.teamInvite(t, sam, org, "member").Code
	flags.during = func() {
		expect(t, "Alex, too late", h.do(t, alex, http.MethodPost, "/identity/me/organisations", map[string]any{"code": code}), http.StatusForbidden, "organisation_suspended")
	}
	expect(t, "remove Sam", remove(), http.StatusNoContent, "")
	if len(flags.removed) != 1 || flags.removed[0] != org {
		t.Errorf("removed %v", flags.removed)
	}
}

func TestRemovingNeedsTheFlagsService(t *testing.T) {
	h := newHarness(t, accounts.ByInvite) // without IDENTITY_FLAGS_URL
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id.String()
	expect(t, "account", h.operate(t, "account/remove", map[string]any{"id": sam, "reason": "x"}), http.StatusServiceUnavailable, "removal_unfinished")
	expect(t, "organisation", h.operate(t, "organisations/"+org+"/remove", map[string]any{"reason": "x"}), http.StatusServiceUnavailable, "removal_unfinished")
	if a := h.me(t, sam); a.Suspended != nil || a.Organisations[0].Suspended != nil {
		t.Errorf("it was locked: %+v", a)
	}
}
