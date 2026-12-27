package flags

import (
	"context"

	"github.com/google/uuid"
)

// What operators can see of anyone's projects, in the admin console (ADR
// 0029). Nothing here changes anything. The handler has already checked,
// with CheckOperator, that the caller is one.

// CheckOperator returns an *operator.Denied unless the caller runs the
// deployment.
func (s *Service) CheckOperator(ctx context.Context) error { return s.members.CheckOperator(ctx) }

// AnyProjects lists any organisation's projects.
func (s *Service) AnyProjects(ctx context.Context, organisationID uuid.UUID, limit int, cursor string) (Page[Project], error) {
	return s.store.Projects(ctx, organisationID, limit, cursor)
}

// AnyFlags lists any project's flags, or ErrNotFound.
func (s *Service) AnyFlags(ctx context.Context, projectID uuid.UUID, limit int, cursor string) (Page[Flag], error) {
	if _, err := s.store.Project(ctx, projectID); err != nil {
		return Page[Flag]{}, err
	}
	return s.store.Flags(ctx, projectID, limit, cursor)
}

// AnySDKKeys lists any project's SDK keys, or ErrNotFound.
func (s *Service) AnySDKKeys(ctx context.Context, projectID uuid.UUID) ([]SDKKey, error) {
	if _, err := s.store.Project(ctx, projectID); err != nil {
		return nil, err
	}
	return s.store.SDKKeys(ctx, projectID)
}

// Usage counts which of the organisations have made something.
func (s *Service) Usage(ctx context.Context, organisationIDs []uuid.UUID) (Usage, error) {
	return s.store.Usage(ctx, organisationIDs)
}
