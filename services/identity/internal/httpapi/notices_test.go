package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Notices (ADR 0033), against a real MongoDB.

func TestNotices(t *testing.T) {
	clock := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, Now: func() time.Time { return clock }, Projects: &fakeProjects{}})
	org := h.join(t, sam, "Sam", h.invite(t).Code).Organisations[0].Id
	h.join(t, alex, "Alex", h.invite(t).Code)
	content := func(message string, from, to time.Duration) map[string]any {
		return map[string]any{"message": message, "level": "warning", "startsAt": clock.Add(from), "endsAt": clock.Add(to)}
	}
	post := func(body map[string]any) (n api.Notice) {
		t.Helper()
		res := h.operate(t, "notices", body)
		expect(t, "post", res, http.StatusCreated, "")
		res.Decode(t, &n)
		return n
	}
	sees := func(user string, want ...string) {
		t.Helper()
		res := h.do(t, user, http.MethodGet, "/identity/notices", nil)
		expect(t, "notices", res, http.StatusOK, "")
		var l api.NoticeList
		res.Decode(t, &l)
		got := []string{}
		for _, n := range l.Items {
			got = append(got, n.Message)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s sees %q, want %q", user, got, want)
		}
	}
	change := func(id uuid.UUID, body map[string]any) servicetest.Response {
		return h.do(t, operator, http.MethodPut, "/identity/operator/notices/"+id.String(), body)
	}

	everyone := post(content(" Down at ten ", -time.Hour, time.Hour))
	forSam := content("Just for Sam", 0, 48*time.Hour)
	forSam["organisationId"] = org
	post(forSam)
	later := post(content("Tomorrow", 24*time.Hour, 48*time.Hour))
	sees(sam, "Just for Sam", "Down at ten")
	sees(alex, "Down at ten")
	sees("newcomer", "Down at ten")

	// Alex dismisses it, twice, and changing it doesn't bring it back.
	for range 2 {
		expect(t, "dismiss", h.do(t, alex, http.MethodPost, "/identity/notices/"+everyone.Id.String()+"/dismiss", nil), http.StatusNoContent, "")
	}
	expect(t, "change", change(everyone.Id, content("Down at eleven", -time.Hour, 2*time.Hour)), http.StatusOK, "")
	sees(alex)
	sees(sam, "Just for Sam", "Down at eleven")

	// They come and go by themselves, or when they're ended.
	clock = clock.Add(25 * time.Hour)
	sees(alex, "Tomorrow")
	end := func(id uuid.UUID) servicetest.Response { return h.operate(t, "notices/"+id.String()+"/end", nil) }
	expect(t, "end", end(later.Id), http.StatusOK, "")
	sees(alex)
	expect(t, "end again", end(later.Id), http.StatusConflict, "notice_ended")
	expect(t, "change an ended one", change(later.Id, content("Again", 0, time.Hour)), http.StatusConflict, "notice_ended")
	early := post(content("Next week", 7*24*time.Hour, 8*24*time.Hour))
	expect(t, "end one that hasn't started", end(early.Id), http.StatusOK, "")

	// What isn't allowed.
	nobody := content("x", 0, time.Hour)
	nobody["organisationId"] = uuid.New()
	for what, body := range map[string]map[string]any{
		"over already": content("x", -2*time.Hour, -time.Hour), "ends first": content("x", 2*time.Hour, time.Hour),
		"empty": content("  ", 0, time.Hour), "too long": content(strings.Repeat("x", 501), 0, time.Hour), "nobody": nobody,
	} {
		expect(t, what, h.operate(t, "notices", body), http.StatusBadRequest, "validation_failed")
	}
	expect(t, "change to be over", change(early.Id, content("x", -2*time.Hour, -time.Hour)), http.StatusBadRequest, "validation_failed")
	missing := uuid.New()
	expect(t, "change a missing one", change(missing, content("x", 0, time.Hour)), http.StatusNotFound, "not_found")
	expect(t, "end a missing one", end(missing), http.StatusNotFound, "not_found")
	expect(t, "dismiss a missing one", h.do(t, sam, http.MethodPost, "/identity/notices/"+missing.String()+"/dismiss", nil), http.StatusNotFound, "not_found")
	expect(t, "post as Sam", h.do(t, sam, http.MethodPost, "/identity/operator/notices", content("x", 0, time.Hour)), http.StatusForbidden, "not_operator")
	expect(t, "list as Sam", h.do(t, sam, http.MethodGet, "/identity/operator/notices", nil), http.StatusForbidden, "not_operator")
	expect(t, "change as Sam", h.do(t, sam, http.MethodPut, "/identity/operator/notices/"+missing.String(), content("x", 0, time.Hour)), http.StatusForbidden, "not_operator")
	expect(t, "end as Sam", h.do(t, sam, http.MethodPost, "/identity/operator/notices/"+missing.String()+"/end", nil), http.StatusForbidden, "not_operator")

	if got := strings.Join(h.actionNames(t), " "); got != "notice_ended notice_created notice_ended notice_changed notice_created notice_created notice_created" {
		t.Errorf("recorded %q", got)
	}
	// An organisation's go with it.
	expect(t, "remove", h.operate(t, "organisations/"+org.String()+"/remove", map[string]any{"reason": "x"}), http.StatusNoContent, "")
	var l api.NoticeList
	h.do(t, operator, http.MethodGet, "/identity/operator/notices", nil).Decode(t, &l)
	if len(l.Items) != 3 || l.Items[0].Message != "Next week" {
		t.Errorf("notices = %+v", l.Items)
	}
}
