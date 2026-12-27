package flags

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

// What operators can see of anyone's projects, and do to them, in the admin
// console, and the record of what they did (ADR 0029). The handler has already checked,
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

// ActionName says what an operator did.
type ActionName string

const (
	// SDKKeyRevoked: they stopped an SDK key from working.
	SDKKeyRevoked ActionName = "sdk_key_revoked"
	// OrganisationRemoved: they deleted all an organisation had here.
	OrganisationRemoved ActionName = "organisation_removed"
	// LimitsChanged: they gave an organisation limits of its own, or took
	// them away.
	LimitsChanged ActionName = "limits_changed"
)

const (
	// SDKKeyTarget is an SDK key, by its organisation's ID, its project's
	// and its own.
	SDKKeyTarget = "sdk_key"
	// OrganisationTarget is an organisation, by its ID.
	OrganisationTarget = "organisation"
)

// Target is what an action was done to.
type Target struct {
	Type string
	ID   string
}

// Action is something an operator did. The store saves it with the change it
// describes, and never changes it. It never holds evaluation contexts, flag
// values or secrets.
type Action struct {
	ID         uuid.UUID
	OperatorID string
	Name       ActionName
	Target     Target
	Reason     string
	At         time.Time
}

// ActionsKeptFor is how long the record keeps an action.
const ActionsKeptFor = 365 * 24 * time.Hour

// Actions lists what operators did, newest first.
func (s *Service) Actions(ctx context.Context, limit int, cursor string) (Page[Action], error) {
	return s.store.Actions(ctx, limit, cursor)
}

// FindSDKKey returns the key with secret, revoked or not, and its project, or
// ErrNotFound. The secret goes no further than its hash.
func (s *Service) FindSDKKey(ctx context.Context, secret string) (SDKKey, Project, error) {
	k, err := s.store.FindSDKKey(ctx, HashSecret(strings.TrimSpace(secret)))
	if err != nil {
		return SDKKey{}, Project{}, err
	}
	p, err := s.store.Project(ctx, k.ProjectID)
	return k, p, err
}

// RevokeAnySDKKey stops any project's key from working. Its project keeps it,
// with the reason, until a member removes it.
func (s *Service) RevokeAnySDKKey(ctx context.Context, operator string, id uuid.UUID, reason string) (SDKKey, error) {
	k, err := s.store.SDKKey(ctx, id)
	if err != nil {
		return SDKKey{}, err
	}
	p, err := s.store.Project(ctx, k.ProjectID)
	if err != nil {
		return SDKKey{}, err
	}
	actionID, err := uuid.NewV7()
	if err != nil {
		return SDKKey{}, err
	}
	return s.store.RevokeSDKKey(ctx, id, Action{
		ID: actionID, OperatorID: operator, Name: SDKKeyRevoked, Reason: strings.TrimSpace(reason), At: s.now().UTC(),
		Target: Target{Type: SDKKeyTarget, ID: p.OrganisationID.String() + "/" + p.ID.String() + "/" + id.String()},
	})
}

// RemoveOrganisation deletes everything an organisation has here, reporting
// whether there was anything. The identity service deletes the organisation
// itself (ADR 0030).
func (s *Service) RemoveOrganisation(ctx context.Context, operator string, id uuid.UUID, reason string) (bool, error) {
	actionID, err := uuid.NewV7()
	if err != nil {
		return false, err
	}
	return s.store.RemoveOrganisation(ctx, id, Action{
		ID: actionID, OperatorID: operator, Name: OrganisationRemoved, Reason: strings.TrimSpace(reason), At: s.now().UTC(),
		Target: Target{Type: OrganisationTarget, ID: id.String()},
	})
}
