package flags

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Counting evaluations (ADR 0031): how many requests each SDK key makes in a
// day. They're counted in memory and saved now and then, so evaluating
// doesn't write to the database each time. Only numbers: nothing of what was
// evaluated, or for whom.

const (
	// SaveEvery is how long counts are kept in memory for.
	SaveEvery = 30 * time.Second
	// CountsKeptFor is over 13 months, so a month can be compared with the
	// same one a year before.
	CountsKeptFor = 400 * 24 * time.Hour
	// saveTimeout is the longest a request waits for others' counts to save.
	saveTimeout = 2 * time.Second
	// MostCounted is how many organisations or projects EvaluationCounts lists.
	MostCounted = 20
)

// Requests is a number of evaluation requests, by kind.
type Requests struct {
	Single, Bulk int64
	// Unchanged are the bulk ones answered 304.
	Unchanged int64
	// Refused are over the rate, and in neither Single nor Bulk.
	Refused int64
}

func (r Requests) plus(o Requests) Requests {
	return Requests{Single: r.Single + o.Single, Bulk: r.Bulk + o.Bulk, Unchanged: r.Unchanged + o.Unchanged, Refused: r.Refused + o.Refused}
}

// KeyCount is an SDK key's requests in a day, to add to what's saved.
type KeyCount struct {
	KeyID, ProjectID uuid.UUID
	// Day is its start, in UTC.
	Day time.Time
	Requests
	LastUsedAt time.Time
}

type keyDay struct {
	key uuid.UUID
	day time.Time
}

type counter struct {
	mu      sync.Mutex
	counts  map[keyDay]KeyCount
	savedAt time.Time
}

func (c *counter) add(n KeyCount) {
	if c.counts == nil {
		c.counts = map[keyDay]KeyCount{}
	}
	id := keyDay{n.KeyID, n.Day}
	if had, ok := c.counts[id]; ok {
		n.Requests = n.plus(had.Requests)
		if had.LastUsedAt.After(n.LastUsedAt) {
			n.LastUsedAt = had.LastUsedAt
		}
	}
	c.counts[id] = n
}

// take empties the counter, if there's anything and it's due.
func (c *counter) take(now time.Time, due bool) []KeyCount {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.counts) == 0 || !due && now.Sub(c.savedAt) < SaveEvery {
		return nil
	}
	out := make([]KeyCount, 0, len(c.counts))
	for _, n := range c.counts {
		out = append(out, n)
	}
	c.counts, c.savedAt = nil, now
	return out
}

// Day is the start of t's day, in UTC.
func Day(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

func (s *Service) count(key SDKKey, r Requests) {
	now := s.now().UTC()
	s.counter.mu.Lock()
	defer s.counter.mu.Unlock()
	s.counter.add(KeyCount{KeyID: key.ID, ProjectID: key.ProjectID, Day: Day(now), Requests: r, LastUsedAt: now})
}

// CountRequest counts a request with key. If counts are due to be saved, it starts that alongside the request.
// Call wait before finishing the request, as Lambda stops everything then.
func (s *Service) CountRequest(ctx context.Context, key SDKKey, r Requests) (wait func() error) {
	s.count(key, r)
	due := s.counter.take(s.now(), false)
	if due == nil {
		return func() error { return nil }
	}
	saved := make(chan error, 1)
	// They're other requests' counts too, so this one going doesn't stop it.
	go func() { saved <- s.saveCounts(context.WithoutCancel(ctx), due) }()
	return func() error { return <-saved }
}

// CountUnchanged counts that a bulk request was answered 304.
func (s *Service) CountUnchanged(key SDKKey) { s.count(key, Requests{Unchanged: 1}) }

// SaveCounts saves what's been counted, due or not: before stopping.
func (s *Service) SaveCounts(ctx context.Context) error {
	return s.saveCounts(ctx, s.counter.take(s.now(), true))
}

func (s *Service) saveCounts(ctx context.Context, counts []KeyCount) error {
	if len(counts) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	err := s.store.AddCounts(ctx, counts)
	if err != nil {
		// Kept for next time.
		s.counter.mu.Lock()
		defer s.counter.mu.Unlock()
		for _, n := range counts {
			s.counter.add(n)
		}
	}
	return err
}

// EvaluationCount is an organisation's or a project's requests.
type EvaluationCount struct {
	OrganisationID uuid.UUID
	// Project is nil when counting by organisation.
	Project *Project
	Requests
	// Previous is how many there were in as many days before.
	Previous int64
	// Days are how many there were on each day, oldest first.
	Days []int64
}

// EvaluationCounts lists the organisations, or projects, with the most
// requests in a number of days up to today, and the first of those days.
// Operators only.
func (s *Service) EvaluationCounts(ctx context.Context, byProject bool, days int) (from, to time.Time, counts []EvaluationCount, err error) {
	to = Day(s.now())
	from = to.AddDate(0, 0, 1-days)
	counts, err = s.store.EvaluationCounts(ctx, byProject, from, days)
	return from, to, counts, err
}
