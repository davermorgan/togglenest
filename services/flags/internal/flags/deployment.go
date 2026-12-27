package flags

import (
	"context"

	"github.com/davermorgan/togglenest/libs/go/about"
)

// Deployment is what's running and how it's set up, for operators to see
// (ADR 0034).
type Deployment struct {
	About             about.Service
	DatabaseReachable bool
	Limits            Limits
}

// WithAbout says what's running.
func (s *Service) WithAbout(a about.Service) *Service {
	s.about = a
	return s
}

// Deployment also asks the database whether it's there.
func (s *Service) Deployment(ctx context.Context) Deployment {
	return Deployment{About: s.about, DatabaseReachable: about.Reachable(ctx, s.store.Ping), Limits: s.limits}
}
