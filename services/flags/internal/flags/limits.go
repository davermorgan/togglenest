package flags

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Limits on what an organisation can make, and how fast its apps can
// evaluate (ADR 0032).

// Limits are the most an organisation can have. 0 isn't a limit: there's
// none, or for an organisation's own, the deployment's.
type Limits struct {
	Projects int
	// Flags and SDKKeys are in each project.
	Flags, SDKKeys int
	// RequestsPerSecond is for each SDK key, on average.
	RequestsPerSecond int
}

// or fills in what's missing from the deployment's.
func (l Limits) or(d Limits) Limits {
	pick := func(own, def int) int {
		if own > 0 {
			return own
		}
		return def
	}
	return Limits{Projects: pick(l.Projects, d.Projects), Flags: pick(l.Flags, d.Flags),
		SDKKeys: pick(l.SDKKeys, d.SDKKeys), RequestsPerSecond: pick(l.RequestsPerSecond, d.RequestsPerSecond)}
}

// LimitError is making more than an organisation can have.
type LimitError struct {
	Limit int
	// Of is what there'd be too many of, and In where: "projects", "an
	// organisation".
	Of, In string
}

func (e *LimitError) Error() string {
	of := e.Of
	if e.Limit == 1 {
		of = strings.TrimSuffix(of, "s")
	}
	return fmt.Sprintf("%s can have up to %d %s", e.In, e.Limit, of)
}

// WithLimits sets the deployment's limits. Without it there are none.
func (s *Service) WithLimits(l Limits) *Service {
	s.limits = l
	return s
}

// checkLimit returns a *LimitError if one more would be too many. Two made
// at the same moment can both be let through: a limit is to keep things
// reasonable, not exact.
func (s *Service) checkLimit(ctx context.Context, organisationID uuid.UUID, limit func(Limits) int, of, in string, count func() (int, error)) error {
	own, err := s.store.Limits(ctx, organisationID)
	if err != nil {
		return err
	}
	most := limit(own.or(s.limits))
	if most == 0 {
		return nil
	}
	n, err := count()
	if err == nil && n >= most {
		return &LimitError{Limit: most, Of: of, In: in}
	}
	return err
}

// OrganisationLimits returns the deployment's limits, and an organisation's
// own. Operators only.
func (s *Service) OrganisationLimits(ctx context.Context, organisationID uuid.UUID) (defaults, own Limits, err error) {
	own, err = s.store.Limits(ctx, organisationID)
	return s.limits, own, err
}

// SetLimits replaces an organisation's own limits. Operators only.
func (s *Service) SetLimits(ctx context.Context, operator string, organisationID uuid.UUID, own Limits, reason string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return s.store.SetLimits(ctx, organisationID, own, Action{
		ID: id, OperatorID: operator, Name: LimitsChanged, Reason: strings.TrimSpace(reason), At: s.now().UTC(),
		Target: Target{Type: OrganisationTarget, ID: organisationID.String()},
	})
}

const (
	// burst is how many seconds' requests a key can make at once, after
	// being quiet that long.
	burst = 10
	// limitFor is how long a key's rate is used before asking again.
	limitFor = time.Minute
)

// limiter holds each SDK key to its rate, in this copy of the service. It's
// a token bucket per key: it fills at the rate, and each request takes one.
type limiter struct {
	mu   sync.Mutex
	keys map[uuid.UUID]*allowance
}

type allowance struct {
	rate   int
	tokens float64
	at     time.Time
	// known is when the rate was last asked for.
	known time.Time
}

// allow takes a token, or says how long until there's one. stale reports
// that the key's rate should be asked for; it only says so once.
func (l *limiter) allow(key uuid.UUID, rate int, now time.Time) (ok bool, wait time.Duration, stale bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keys == nil {
		l.keys = map[uuid.UUID]*allowance{}
	}
	b, seen := l.keys[key]
	if !seen {
		b = &allowance{rate: rate, tokens: float64(rate * burst), at: now}
		l.keys[key] = b
	}
	if now.Sub(b.known) >= limitFor {
		b.known, stale = now, true
	}
	if b.rate == 0 {
		return true, 0, stale
	}
	b.tokens = min(b.tokens+now.Sub(b.at).Seconds()*float64(b.rate), float64(b.rate*burst))
	b.at = now
	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) / float64(b.rate) * float64(time.Second)), stale
	}
	b.tokens--
	return true, 0, stale
}

// setRate changes a key's rate. A quiet key keeps its burst.
func (l *limiter) setRate(key uuid.UUID, rate int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.keys[key]; b != nil && b.rate != rate {
		b.rate, b.tokens = rate, float64(rate*burst)
	}
}

// Allow reports whether a request with key is within its rate, and if not
// how many seconds to wait. Now and then it asks for the key's rate, which
// is used from the next request: call wait before finishing this one.
func (s *Service) Allow(ctx context.Context, key SDKKey) (ok bool, retryAfter int, wait func() error) {
	ok, d, stale := s.limiter.allow(key.ID, s.limits.RequestsPerSecond, s.now())
	wait = func() error { return nil }
	if stale {
		asked := make(chan error, 1)
		go func() {
			ctx, cancel := context.WithTimeout(ctx, saveTimeout)
			defer cancel()
			own, err := s.store.ProjectLimits(ctx, key.ProjectID)
			if err == nil {
				s.limiter.setRate(key.ID, own.or(s.limits).RequestsPerSecond)
			}
			asked <- err
		}()
		wait = func() error { return <-asked }
	}
	return ok, int(math.Ceil(max(d.Seconds(), 1))), wait
}
