package httpapi_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davermorgan/togglenest/libs/go/servicetest"
	"github.com/davermorgan/togglenest/services/flags/internal/api"
)

// Counting evaluations (ADR 0031), against a real MongoDB.

func (h *harness) evaluate(t *testing.T, secret, flag, etag string) servicetest.Response {
	t.Helper()
	path := "/flags/ofrep/v1/evaluate/flags"
	if flag != "" {
		path += "/" + flag
	}
	header := map[string]string{"X-API-Key": secret}
	if etag != "" {
		header["If-None-Match"] = etag
	}
	return h.Do(t, servicetest.Request{Method: http.MethodPost, Path: path, Header: header,
		Body: map[string]any{"context": map[string]any{"targetingKey": "someone-private"}}})
}

func (h *harness) counts(t *testing.T, query string) api.EvaluationCounts {
	t.Helper()
	if err := h.svc.SaveCounts(t.Context()); err != nil {
		t.Fatal(err)
	}
	res := h.do(t, ops, http.MethodGet, "/flags/operator/evaluations?"+query, nil)
	if res.Status != http.StatusOK {
		t.Fatalf("counts: %d %s", res.Status, res.Body)
	}
	var c api.EvaluationCounts
	res.Decode(t, &c)
	return c
}

func TestCountingEvaluations(t *testing.T) {
	h := newHarness(t)
	*h.now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	shop, app := h.project(t), h.project(t)
	h.flag(t, shop, checkout())
	shopKey, appKey := h.sdkKey(t, shop, "production"), h.sdkKey(t, app, "production")
	keys := fmt.Sprintf("/flags/projects/%s/sdk-keys", shop.Id)
	usage := func() (u api.Usage) {
		h.do(t, ops, http.MethodGet, "/flags/operator/usage?organisationId="+samsOrg.String(), nil).Decode(t, &u)
		return u
	}
	var l api.SdkKeyList
	h.do(t, sam, http.MethodGet, keys, nil).Decode(t, &l)
	if l.Items[0].LastUsedAt != nil || usage().Evaluating != 0 {
		t.Errorf("used before it was: %+v, %+v", l.Items[0], usage())
	}

	// A week ago: two. Today: one, all twice (the second unchanged), one that
	// isn't there, and one for the other project.
	for range 2 {
		h.evaluate(t, shopKey, "new-checkout", "")
	}
	*h.now = h.now.AddDate(0, 0, 7)
	h.evaluate(t, shopKey, "new-checkout", "")
	etag := h.evaluate(t, shopKey, "", "").Header.Get("ETag")
	if res := h.evaluate(t, shopKey, "", etag); res.Status != http.StatusNotModified {
		t.Fatalf("again: %d", res.Status)
	}
	h.evaluate(t, shopKey, "nothing", "")
	h.evaluate(t, appKey, "", "")
	h.evaluate(t, "tn_wrong", "", "")

	byProject := h.counts(t, "by=project")
	if byProject.From.String() != "2026-12-21" || byProject.To.String() != "2026-12-27" || len(byProject.Items) != 2 {
		t.Fatalf("by project = %+v", byProject)
	}
	first := byProject.Items[0]
	if first.Project.Id != shop.Id || first.Project.Name != "Web shop" || first.OrganisationId != samsOrg ||
		first.Requests != 4 || first.Single != 2 || first.Bulk != 2 || first.Unchanged != 1 || first.Previous != 2 ||
		!slices.Equal(first.Days, []int64{0, 0, 0, 0, 0, 0, 4}) {
		t.Errorf("the shop = %+v", first)
	}
	byOrganisation := h.counts(t, "by=organisation&days=30")
	if len(byOrganisation.Items) != 1 || byOrganisation.Items[0].Project != nil || byOrganisation.Items[0].Requests != 7 ||
		byOrganisation.Items[0].Days[22] != 2 || byOrganisation.Items[0].Days[29] != 5 {
		t.Errorf("by organisation = %+v", byOrganisation)
	}

	h.do(t, sam, http.MethodGet, keys, nil).Decode(t, &l)
	if l.Items[0].LastUsedAt == nil || !l.Items[0].LastUsedAt.Equal(*h.now) {
		t.Errorf("last used = %v", l.Items[0].LastUsedAt)
	}
	if u := usage(); u.Evaluating != 1 {
		t.Errorf("usage = %+v", u)
	}
	if strings.Contains(h.logs.String(), "someone-private") {
		t.Error("the context is in the logs")
	}
	if res := h.do(t, sam, http.MethodGet, "/flags/operator/evaluations?by=project", nil); res.Status != http.StatusForbidden {
		t.Errorf("as Sam: %d", res.Status)
	}
	if res := h.do(t, ops, http.MethodGet, "/flags/operator/evaluations?by=project&days=91", nil); res.Status != http.StatusBadRequest {
		t.Errorf("91 days: %d", res.Status)
	}

	// They go with the organisation.
	h.do(t, ops, http.MethodPost, "/flags/operator/organisations/"+samsOrg.String()+"/remove", map[string]any{"reason": "Closed"})
	if c := h.counts(t, "by=project"); len(c.Items) != 0 {
		t.Errorf("once removed = %+v", c.Items)
	}
}
