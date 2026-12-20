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
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
	"github.com/davermorgan/togglenest/services/flags/internal/members"
)

func TestRole(t *testing.T) {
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

	role, err := c.Role(ctx, org)
	if err != nil || role != "owner" {
		t.Fatalf("role = %q, %v", role, err)
	}
	if sawAuth != "Bearer sams-token" {
		t.Fatalf("identity saw Authorization %q, want the caller's token", sawAuth)
	}
	if _, err := c.Role(ctx, uuid.New()); !errors.Is(err, flags.ErrNotMember) {
		t.Fatalf("not a member: %v", err)
	}
	if _, err := c.Role(ctx, uuid.MustParse("00000000-0000-0000-0000-000000000500")); err == nil || errors.Is(err, flags.ErrNotMember) {
		t.Fatalf("identity failing: %v", err)
	}

	identity.Close()
	if _, err := c.Role(ctx, org); err == nil {
		t.Fatal("identity down: no error")
	}
}
