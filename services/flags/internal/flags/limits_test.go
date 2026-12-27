package flags_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

func TestRate(t *testing.T) {
	st := newFakeStore()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	svc := flags.NewService(st, nil).WithClock(func() time.Time { return now }).WithLimits(flags.Limits{RequestsPerSecond: 2})
	key := flags.SDKKey{ID: uuid.New(), ProjectID: uuid.New()}
	allowed := func(k flags.SDKKey, tries int) (n int) {
		t.Helper()
		for range tries {
			ok, retryAfter, wait := svc.Allow(t.Context(), k)
			if err := wait(); err != nil {
				t.Error(err)
			}
			if ok {
				n++
			} else if retryAfter != 1 {
				t.Errorf("retry after %d", retryAfter)
			}
		}
		return n
	}
	if n := allowed(key, 50); n != 20 {
		t.Errorf("at once: %d, want 10 seconds' worth", n)
	}
	now = now.Add(3 * time.Second)
	if n := allowed(key, 50); n != 6 {
		t.Errorf("3 seconds later: %d", n)
	}
	if n := allowed(flags.SDKKey{ID: uuid.New()}, 5); n != 5 {
		t.Errorf("another key: %d", n)
	}
	// The organisation gets its own rate, known within a minute.
	st.own.RequestsPerSecond = 5
	now = now.Add(time.Minute)
	allowed(key, 1)
	if n := allowed(key, 100); n != 50 {
		t.Errorf("with its own rate: %d", n)
	}
	// Not knowing isn't a reason to refuse, or to let everything through.
	st.countsFail = errors.New("the database is down")
	now = now.Add(time.Minute)
	ok, _, wait := svc.Allow(t.Context(), key)
	if err := wait(); !ok || err == nil {
		t.Errorf("allowed %v, %v", ok, err)
	}
	if n := allowed(key, 100); n != 49 {
		t.Errorf("with the last rate known: %d", n)
	}
}

func TestNoRate(t *testing.T) {
	svc := flags.NewService(newFakeStore(), nil)
	for range 1000 {
		ok, _, wait := svc.Allow(t.Context(), flags.SDKKey{})
		if _ = wait(); !ok {
			t.Fatal("refused without a limit")
		}
	}
}
