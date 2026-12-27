package flags_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

func TestCounting(t *testing.T) {
	st := newFakeStore()
	now := time.Date(2026, 12, 27, 23, 59, 0, 0, time.UTC)
	svc := flags.NewService(st, nil).WithClock(func() time.Time { return now })
	key := flags.SDKKey{ID: uuid.New(), ProjectID: uuid.New()}
	count := func(bulk bool) {
		t.Helper()
		r := flags.Requests{Single: 1}
		if bulk {
			r = flags.Requests{Bulk: 1}
		}
		if err := svc.CountRequest(t.Context(), key, r)(); err != nil {
			t.Fatal(err)
		}
	}
	// The first is saved at once, and the rest wait.
	count(false)
	if len(st.saved) != 1 || st.saved[0].Single != 1 || !st.saved[0].LastUsedAt.Equal(now) {
		t.Fatalf("saved %+v", st.saved)
	}
	now = now.Add(20 * time.Second)
	count(true)
	svc.CountUnchanged(key)
	count(true)
	if len(st.saved) != 1 {
		t.Fatalf("saved too soon: %+v", st.saved)
	}
	// Saving fails: they're kept, with those since, on the days they were.
	now = now.Add(time.Minute)
	st.countsFail = errors.New("the database is down")
	if err := svc.CountRequest(t.Context(), key, flags.Requests{Single: 1})(); err == nil {
		t.Error("no error")
	}
	st.countsFail, st.saved = nil, nil
	if err := svc.SaveCounts(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := map[int]flags.Requests{}
	for _, n := range st.saved {
		got[n.Day.Day()] = n.Requests
	}
	if len(got) != 2 || got[27] != (flags.Requests{Bulk: 2, Unchanged: 1}) || got[28] != (flags.Requests{Single: 1}) {
		t.Errorf("saved %+v", got)
	}
	// Nothing's saved twice.
	st.saved = nil
	if err := svc.SaveCounts(t.Context()); err != nil || len(st.saved) != 0 {
		t.Errorf("saved again: %+v, %v", st.saved, err)
	}
	// Many at once lose none.
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() { _ = svc.CountRequest(t.Context(), key, flags.Requests{Single: 1})() })
	}
	wg.Wait()
	_ = svc.SaveCounts(t.Context())
	total := int64(0)
	for _, n := range st.saved {
		total += n.Single
	}
	if total != 200 {
		t.Errorf("counted %d of 200", total)
	}
}
