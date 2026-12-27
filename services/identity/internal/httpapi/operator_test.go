package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// operatorOperations is every operation only operators can use.
var operatorOperations = []servicetest.Request{
	{Method: http.MethodGet, Path: "/identity/operator"},
	{Method: http.MethodGet, Path: "/identity/operator/actions"},
	{Method: http.MethodGet, Path: "/identity/invite-codes"},
	{Method: http.MethodPost, Path: "/identity/invite-codes", Body: map[string]any{}},
}

func TestOperatorOperationsAreForOperators(t *testing.T) {
	h := newHarness(t, accounts.Open)
	h.join(t, sam, "Sam", "")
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
