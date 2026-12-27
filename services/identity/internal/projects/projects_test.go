package projects_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/onbehalf"
	"github.com/davermorgan/togglenest/services/identity/internal/projects"
)

func TestRemove(t *testing.T) {
	org := uuid.New()
	status := http.StatusNoContent
	flags := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Reason string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Method != http.MethodPost || r.URL.Path != "/api/flags/operator/organisations/"+org.String()+"/remove" ||
			r.Header.Get("Authorization") != "Bearer ops-token" || body.Reason != "Closed" {
			t.Errorf("%s %s, body %+v", r.Method, r.URL.Path, body)
		}
		w.WriteHeader(status)
	}))
	defer flags.Close()
	c, err := projects.New(flags.URL + "/api/flags")
	if err != nil {
		t.Fatal(err)
	}
	ctx := onbehalf.WithAuthorization(context.Background(), "Bearer ops-token")
	if err := c.Remove(ctx, org, "Closed"); err != nil {
		t.Errorf("remove: %v", err)
	}
	status = http.StatusForbidden
	if err := c.Remove(ctx, org, "Closed"); err == nil {
		t.Error("refused: no error")
	}
	flags.Close()
	if err := c.Remove(ctx, org, "Closed"); err == nil {
		t.Error("flags is down: no error")
	}
}
