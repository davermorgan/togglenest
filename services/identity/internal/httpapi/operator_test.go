package httpapi_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// operatorOperations is every operation only operators can use.
var operatorOperations = []servicetest.Request{
	{Method: http.MethodGet, Path: "/identity/operator"},
	{Method: http.MethodGet, Path: "/identity/operator/actions"},
	{Method: http.MethodGet, Path: "/identity/operator/accounts"},
	{Method: http.MethodGet, Path: "/identity/operator/account?id=" + operator},
	{Method: http.MethodGet, Path: "/identity/operator/organisations"},
	{Method: http.MethodGet, Path: "/identity/operator/joined"},
	{Method: http.MethodGet, Path: "/identity/operator/deployment"},
	{Method: http.MethodPost, Path: "/identity/operator/invite-codes", Body: map[string]any{"count": 1}},
	{Method: http.MethodGet, Path: "/identity/invite-codes"},
	{Method: http.MethodPost, Path: "/identity/invite-codes", Body: map[string]any{}},
}

func TestOperatorOperationsAreForOperators(t *testing.T) {
	h := newHarness(t, accounts.Open)
	h.join(t, sam, "Sam", "")
	h.join(t, operator, "Ops", "")
	for _, req := range operatorOperations {
		req.User = sam
		expect(t, req.Method+" "+req.Path+" as Sam", h.Do(t, req), http.StatusForbidden, "not_operator")
		req.User = ""
		expect(t, req.Method+" "+req.Path+" as nobody", h.Do(t, req), http.StatusUnauthorized, "unauthorized")
		// Any sign-in will do when no strength is configured.
		req.User = operator
		if res := h.Do(t, req); res.Status >= 300 {
			t.Errorf("%s %s as an operator: %d %s", req.Method, req.Path, res.Status, res.Body)
		}
	}
}

func TestOperatorsSignInStrongly(t *testing.T) {
	h := newHarnessWith(t, accounts.Options{SignUp: accounts.ByInvite, OperatorACR: []string{"mfa", "passkey"}})
	h.join(t, operator, "Ops", "")
	for _, req := range operatorOperations {
		req.User = operator
		for _, acr := range []string{"", "password"} {
			req.Header = map[string]string{"X-Auth-Acr": acr}
			res := h.Do(t, req)
			expect(t, req.Method+" "+req.Path+" with acr "+acr, res, http.StatusForbidden, "step_up_required")
			var p api.Problem
			res.Decode(t, &p)
			if p.AcrValues == nil || *p.AcrValues != "mfa passkey" {
				t.Errorf("acrValues = %v", p.AcrValues)
			}
		}
		req.Header = map[string]string{"X-Auth-Acr": "passkey"}
		if res := h.Do(t, req); res.Status >= 300 {
			t.Errorf("%s %s with a passkey: %d %s", req.Method, req.Path, res.Status, res.Body)
		}
		// Signing in strongly doesn't make anyone an operator.
		req.User = sam
		expect(t, req.Method+" "+req.Path+" as Sam", h.Do(t, req), http.StatusForbidden, "not_operator")
	}
}

func TestOperatorActions(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	var codes []string
	for range 3 {
		codes = append(codes, h.invite(t).Code)
	}
	// Ops joins after the first actions: they're named from then on.
	h.join(t, operator, "Ops", "")

	var got []api.OperatorAction
	for path := "/identity/operator/actions?limit=2"; ; {
		res := h.do(t, operator, http.MethodGet, path, nil)
		expect(t, path, res, http.StatusOK, "")
		var list api.OperatorActionList
		res.Decode(t, &list)
		got = append(got, list.Items...)
		if list.NextCursor == nil {
			break
		}
		path = "/identity/operator/actions?limit=2&cursor=" + *list.NextCursor
	}
	if len(got) != len(codes) {
		t.Fatalf("%d actions, want %d: reading isn't recorded", len(got), len(codes))
	}
	for i, a := range got {
		if a.Action != "invite_code_created" || a.Operator.Id != operator || a.Operator.DisplayName == nil || *a.Operator.DisplayName != "Ops" ||
			a.Target.Type != "invite_code" || a.Target.Id != codes[len(codes)-1-i] || a.At.IsZero() {
			t.Errorf("action %d = %+v", i, a)
		}
	}
	expect(t, "a bad cursor", h.do(t, operator, http.MethodGet, "/identity/operator/actions?cursor=nonsense", nil), http.StatusBadRequest, "validation_failed")

	if strings.Contains(h.logs.String(), "for a friend") || strings.Contains(h.logs.String(), codes[0]) {
		t.Error("a note or code is in the logs")
	}
}

// A change and its record are saved together, or neither is.
func TestNoRecordNoChange(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	h.invite(t)
	db := mongoClient.Database(h.db)
	ctx := context.Background()
	if err := db.RunCommand(ctx, bson.D{{Key: "collMod", Value: "operatorActions"}, {Key: "validator", Value: bson.M{"never": true}}}).Err(); err != nil {
		t.Fatal(err)
	}
	res := h.do(t, operator, http.MethodPost, "/identity/invite-codes", map[string]any{})
	if res.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d %s", res.Status, res.Body)
	}
	if n, err := db.Collection("inviteCodes").CountDocuments(ctx, bson.M{}); err != nil || n != 1 {
		t.Errorf("%d codes (%v), want only the first", n, err)
	}
}

// find pages through a search, two at a time, returning the names found.
func (h *harness) find(t *testing.T, what, search string) []string {
	t.Helper()
	names := []string{}
	cursor := ""
	for {
		res := h.do(t, operator, http.MethodGet, "/identity/operator/"+what+"?limit=2&search="+url.QueryEscape(search)+cursor, nil)
		expect(t, "find "+search, res, http.StatusOK, "")
		var list struct {
			Items []struct{ Name, DisplayName string }
			Next  *string `json:"nextCursor"`
		}
		res.Decode(t, &list)
		for _, i := range list.Items {
			names = append(names, i.Name+i.DisplayName)
		}
		if list.Next == nil {
			return names
		}
		cursor = "&cursor=" + *list.Next
	}
}

func TestFindingAccountsAndOrganisations(t *testing.T) {
	h := newHarness(t, accounts.Open)
	ids := map[string]uuid.UUID{}
	for i, name := range []string{"Zoë Park", "sam lee", "Sam Rivera", "SAMANTHA", "Al.x (dev)", "Sám Ito"} {
		a := h.join(t, "find|"+string(rune('a'+i)), name, "")
		ids[name] = a.Organisations[0].Id
	}
	for _, c := range []struct {
		search string
		want   string
	}{
		{"", "Al.x (dev),Sám Ito,sam lee,Sam Rivera,SAMANTHA,Zoë Park"},
		{"sam", "Sám Ito,sam lee,Sam Rivera,SAMANTHA"},
		{" Sam R ", "Sam Rivera"},
		{"zoe", "Zoë Park"},
		{"al.x (", "Al.x (dev)"},
		{"a.", ""}, // not a pattern
		{"rivera", ""},
		{"find|a", "Zoë Park"}, // an exact ID
		{"find|", ""},          // but not part of one
	} {
		if got := strings.Join(h.find(t, "accounts", c.search), ","); got != c.want {
			t.Errorf("accounts %q: %s, want %s", c.search, got, c.want)
		}
	}
	all := h.find(t, "organisations", "sam")
	if len(all) != 4 {
		t.Errorf("organisations sam: %v", all)
	}
	if got := h.find(t, "organisations", ids["Sam Rivera"].String()); len(got) != 1 || !strings.HasPrefix(got[0], "Sam Rivera") {
		t.Errorf("an organisation by ID: %v", got)
	}
	for _, cursor := range []string{"nonsense", "MA", "LTE"} { // not base64 of a number, 0, -1
		for _, what := range []string{"accounts", "organisations"} {
			expect(t, "cursor "+cursor, h.do(t, operator, http.MethodGet, "/identity/operator/"+what+"?cursor="+cursor, nil), http.StatusBadRequest, "validation_failed")
		}
	}
	// What was searched for, and who was found, isn't in the logs.
	for _, private := range []string{"zoe", "Zoë", "Rivera"} {
		if strings.Contains(h.logs.String(), private) {
			t.Errorf("%q is in the logs", private)
		}
	}
}

func TestAnyAccount(t *testing.T) {
	h := newHarness(t, accounts.ByInvite)
	code := h.invite(t).Code
	h.join(t, alex, "Alex", code) // an ID with a | in it
	h.join(t, operator, "Ops", "")
	get := func(id string) servicetest.Response {
		return h.do(t, operator, http.MethodGet, "/identity/operator/account?id="+url.QueryEscape(id), nil)
	}
	var a api.FoundAccountDetail
	res := get(alex)
	expect(t, "Alex", res, http.StatusOK, "")
	res.Decode(t, &a)
	if a.Id != alex || a.DisplayName != "Alex" || a.Operator || len(a.Organisations) != 1 || a.Organisations[0].Role != "owner" ||
		a.InviteCode == nil || a.InviteCode.Code != code || a.InviteCode.Note == nil || *a.InviteCode.Note != "for a friend" {
		t.Errorf("Alex = %+v", a)
	}
	a = api.FoundAccountDetail{}
	get(operator).Decode(t, &a)
	if !a.Operator || a.InviteCode != nil {
		t.Errorf("Ops = %+v", a)
	}
	expect(t, "nobody", get("nobody"), http.StatusNotFound, "not_joined")
	expect(t, "Alex looking", h.do(t, alex, http.MethodGet, "/identity/operator/account?id="+operator, nil), http.StatusForbidden, "not_operator")
}

func TestMakeOwner(t *testing.T) {
	h := newHarness(t, accounts.Open)
	org := h.join(t, sam, "Sam", "").Organisations[0].Id
	h.join(t, alex, "Alex", h.teamInvite(t, sam, org, "member").Code)
	h.join(t, operator, "Ops", "")
	path := "/identity/operator/organisations/" + org.String()

	var o api.FoundOrganisationDetail
	res := h.do(t, operator, http.MethodGet, path, nil)
	expect(t, "the organisation", res, http.StatusOK, "")
	res.Decode(t, &o)
	if o.Id != org || len(o.Members) != 2 || o.Members[1].AccountId != alex || o.Members[1].Role != "member" {
		t.Fatalf("organisation = %+v", o)
	}
	member := o.Members[1].Id
	make := func(user, path, member, reason string) servicetest.Response {
		return h.do(t, user, http.MethodPost, path+"/owners", map[string]any{"memberId": member, "reason": reason})
	}
	expect(t, "as Sam", make(sam, path, member, "please"), http.StatusForbidden, "not_operator")
	expect(t, "reading as Sam", h.do(t, sam, http.MethodGet, path, nil), http.StatusForbidden, "not_operator")
	expect(t, "without a reason", make(operator, path, member, "  "), http.StatusBadRequest, "validation_failed")
	expect(t, "not a member", make(operator, path, strings.Repeat("0", 24), "x"), http.StatusNotFound, "not_member")
	other := "/identity/operator/organisations/" + uuid.NewString()
	expect(t, "no organisation", make(operator, other, member, "x"), http.StatusNotFound, "not_member")
	expect(t, "reading no organisation", h.do(t, operator, http.MethodGet, other, nil), http.StatusNotFound, "not_member")

	res = make(operator, path, member, " Sam lost their phone ")
	expect(t, "make Alex an owner", res, http.StatusOK, "")
	res.Decode(t, &o)
	if o.Members[0].Role != "owner" || o.Members[1].Role != "owner" {
		t.Errorf("both should own it: %+v", o.Members)
	}
	expect(t, "again", make(operator, path, member, "x"), http.StatusConflict, "already_owner")

	// Everyone in it can see an operator did that, until the role changes.
	ms := h.members(t, sam, org)
	if ms[0].MadeOwnerByOperatorAt != nil || ms[1].MadeOwnerByOperatorAt == nil {
		t.Errorf("members = %+v", ms)
	}
	for _, role := range []string{"member", "owner"} {
		expect(t, "change role", h.do(t, sam, http.MethodPut, orgPath(org, "members/"+member), map[string]any{"role": role}), http.StatusOK, "")
	}
	if ms := h.members(t, sam, org); ms[1].MadeOwnerByOperatorAt != nil {
		t.Error("Sam made Alex an owner this time")
	}

	// Recorded once, with the reason, which isn't logged.
	var list api.OperatorActionList
	h.do(t, operator, http.MethodGet, "/identity/operator/actions", nil).Decode(t, &list)
	if len(list.Items) != 1 || list.Items[0].Action != "owner_made" || list.Items[0].Target.Id != org.String()+"/"+member ||
		list.Items[0].Reason == nil || *list.Items[0].Reason != "Sam lost their phone" {
		t.Errorf("actions = %+v", list.Items)
	}
	if strings.Contains(h.logs.String(), "phone") {
		t.Error("the reason is in the logs")
	}
}
