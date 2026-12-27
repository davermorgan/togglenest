package members_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/onbehalf"
	"github.com/davermorgan/togglenest/libs/go/operator"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
	"github.com/davermorgan/togglenest/services/flags/internal/members"
)

func TestMembership(t *testing.T) {
	org := uuid.MustParse("01940000-0000-7000-8000-000000000001")
	var sawAuth string
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		switch {
		case !strings.HasSuffix(r.URL.Path, "/membership"):
			w.WriteHeader(http.StatusTeapot)
		case strings.Contains(r.URL.Path, org.String()):
			w.Header().Set("Content-Type", "application/json")
			// JSON from a fake identity service, not HTML: nothing to escape.
			_, _ = w.Write([]byte(`{"organisationId":"` + org.String() + `","accountId":"sam","role":"owner"}`)) // nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
		case strings.Contains(r.URL.Path, "00000000-0000-0000-0000-000000000500"):
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"type":"/problems/not-member","title":"x","status":404,"code":"not_member"}`))
		}
	}))
	defer identity.Close()

	c, err := members.New(identity.URL + "/api/identity")
	if err != nil {
		t.Fatal(err)
	}
	ctx := onbehalf.WithAuthorization(context.Background(), "Bearer sams-token")

	m, err := c.Membership(ctx, org)
	if err != nil || m != (flags.Membership{Role: "owner"}) {
		t.Fatalf("membership = %+v, %v", m, err)
	}
	if sawAuth != "Bearer sams-token" {
		t.Fatalf("identity saw Authorization %q, want the caller's token", sawAuth)
	}
	if _, err := c.Membership(ctx, uuid.New()); !errors.Is(err, flags.ErrNotMember) {
		t.Fatalf("not a member: %v", err)
	}
	if _, err := c.Membership(ctx, uuid.MustParse("00000000-0000-0000-0000-000000000500")); err == nil || errors.Is(err, flags.ErrNotMember) {
		t.Fatalf("identity failing: %v", err)
	}

	identity.Close()
	if _, err := c.Membership(ctx, org); err == nil {
		t.Fatal("identity down: no error")
	}
}

func TestCheckOperator(t *testing.T) {
	status, body := http.StatusNoContent, ""
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/identity/operator" || r.Header.Get("Authorization") != "Bearer ops-token" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		// JSON from a fake identity service, not HTML: nothing to escape.
		_, _ = w.Write([]byte(body)) // nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
	}))
	defer identity.Close()
	c, err := members.New(identity.URL + "/api/identity")
	if err != nil {
		t.Fatal(err)
	}
	ctx := onbehalf.WithAuthorization(context.Background(), "Bearer ops-token")
	if err := c.CheckOperator(ctx); err != nil {
		t.Errorf("an operator: %v", err)
	}
	var denied *operator.Denied
	status, body = http.StatusForbidden, `{"type":"/problems/not-operator","title":"No","status":403,"code":"not_operator"}`
	if err := c.CheckOperator(ctx); !errors.As(err, &denied) || *denied != (operator.Denied{Code: "not_operator", Title: "No"}) {
		t.Errorf("anyone else: %v", err)
	}
	body = `{"type":"/problems/step-up-required","title":"Again","status":403,"code":"step_up_required","acrValues":"mfa"}`
	if err := c.CheckOperator(ctx); !errors.As(err, &denied) || denied.Code != "step_up_required" || denied.ACRValues != "mfa" {
		t.Errorf("signed in weakly: %v", err)
	}
	// Anything but a clear yes isn't one.
	for _, status = range []int{http.StatusOK, http.StatusUnauthorized, http.StatusInternalServerError} {
		if err := c.CheckOperator(ctx); err == nil || errors.As(err, &denied) {
			t.Errorf("status %d: %v", status, err)
		}
	}
	identity.Close()
	if err := c.CheckOperator(ctx); err == nil {
		t.Error("identity down: no error")
	}
}

func TestSuspended(t *testing.T) {
	status, body := http.StatusOK, `{"organisationId":"01940000-0000-7000-8000-000000000001","accountId":"sam","role":"owner","organisationSuspended":true}`
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		if status == http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		// JSON from a fake identity service, not HTML: nothing to escape.
		_, _ = w.Write([]byte(body)) // nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
	}))
	defer identity.Close()
	c, err := members.New(identity.URL)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := c.Membership(context.Background(), uuid.New()); err != nil || !m.Suspended {
		t.Errorf("a suspended organisation: %+v, %v", m, err)
	}
	status, body = http.StatusForbidden, `{"type":"/problems/account-suspended","title":"x","status":403,"code":"account_suspended"}`
	if _, err := c.Membership(context.Background(), uuid.New()); !errors.Is(err, flags.ErrAccountSuspended) {
		t.Errorf("a suspended account: %v", err)
	}
}
