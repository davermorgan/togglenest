package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Suspending and removing accounts and organisations (ADR 0030).

// Projects is the flags service, as this one needs it.
type Projects interface {
	// Remove deletes everything an organisation has there. Doing it again is
	// fine.
	Remove(ctx context.Context, organisationID uuid.UUID, reason string) error
}

// CheckAccount returns ErrAccountSuspended if operators have stopped the
// caller. Someone who hasn't joined isn't stopped, and operators can't be.
func (s *Service) CheckAccount(ctx context.Context, caller string) error {
	if s.IsOperator(caller) {
		return nil
	}
	a, err := s.store.Account(ctx, caller)
	if errors.Is(err, ErrNotJoined) {
		return nil
	}
	if err == nil && s.Stopped(a.Standing) {
		return ErrAccountSuspended
	}
	return err
}

// Stopped is Standing.Stopped, now.
func (s *Service) Stopped(st Standing) bool { return st.Stopped(s.opts.Now()) }

// Suspended is Standing.Suspended, now.
func (s *Service) Suspended(st Standing) *Suspension { return st.Suspended(s.opts.Now()) }

func (s *Service) suspension(reason string, until *time.Time) (*Suspension, error) {
	if until != nil && !until.After(s.opts.Now()) {
		return nil, ErrUntilPast
	}
	return &Suspension{Reason: strings.TrimSpace(reason), Until: until}, nil
}

func (s *Service) accountAction(by Caller, name ActionName, id, reason string) (Action, error) {
	if err := s.CheckOperator(by); err != nil {
		return Action{}, err
	}
	// Whoever runs the deployment is set by its configuration alone.
	if s.IsOperator(id) {
		return Action{}, ErrIsOperator
	}
	return newAction(by, name, Target{Type: AccountTarget, ID: id}, strings.TrimSpace(reason), s.opts.Now().UTC())
}

func (s *Service) organisationAction(by Caller, name ActionName, id uuid.UUID, reason string) (Action, error) {
	if err := s.CheckOperator(by); err != nil {
		return Action{}, err
	}
	return newAction(by, name, Target{Type: OrganisationTarget, ID: id.String()}, strings.TrimSpace(reason), s.opts.Now().UTC())
}

// SuspendAccount stops someone using Togglenest, until then if it isn't nil.
// Operators only.
func (s *Service) SuspendAccount(ctx context.Context, by Caller, id, reason string, until *time.Time) error {
	a, err := s.accountAction(by, AccountSuspended, id, reason)
	if err != nil {
		return err
	}
	to, err := s.suspension(reason, until)
	if err != nil {
		return err
	}
	return s.store.SuspendAccount(ctx, id, to, a)
}

// LiftAccount ends an account's suspension. Operators only.
func (s *Service) LiftAccount(ctx context.Context, by Caller, id, reason string) error {
	a, err := s.accountAction(by, AccountLifted, id, reason)
	if err != nil {
		return err
	}
	return s.store.SuspendAccount(ctx, id, nil, a)
}

// SuspendOrganisation stops anyone changing an organisation or what it has,
// until then if it isn't nil. Its SDK keys keep working. Operators only.
func (s *Service) SuspendOrganisation(ctx context.Context, by Caller, id uuid.UUID, reason string, until *time.Time) error {
	a, err := s.organisationAction(by, OrganisationSuspended, id, reason)
	if err != nil {
		return err
	}
	to, err := s.suspension(reason, until)
	if err != nil {
		return err
	}
	return s.store.SuspendOrganisation(ctx, id, to, a)
}

// LiftOrganisation ends an organisation's suspension. Operators only.
func (s *Service) LiftOrganisation(ctx context.Context, by Caller, id uuid.UUID, reason string) error {
	a, err := s.organisationAction(by, OrganisationLifted, id, reason)
	if err != nil {
		return err
	}
	return s.store.SuspendOrganisation(ctx, id, nil, a)
}

// RemoveOrganisation deletes an organisation and everything it has, here and
// in the flags service. It's locked first, so if this fails part of the way
// nothing is added to it, and doing it again finishes it. Operators only.
func (s *Service) RemoveOrganisation(ctx context.Context, by Caller, id uuid.UUID, reason string) error {
	a, err := s.organisationAction(by, OrganisationRemoved, id, reason)
	if err != nil {
		return err
	}
	if s.opts.Projects == nil {
		return fmt.Errorf("%w: IDENTITY_FLAGS_URL isn't set", ErrRemovalUnfinished)
	}
	if err := s.store.StartRemovingOrganisation(ctx, id); err != nil {
		return err
	}
	return s.finishRemoving(ctx, id, a)
}

func (s *Service) finishRemoving(ctx context.Context, id uuid.UUID, a Action) error {
	if err := s.opts.Projects.Remove(ctx, id, a.Reason); err != nil {
		return fmt.Errorf("%w: %w", ErrRemovalUnfinished, err)
	}
	return s.store.RemoveOrganisation(ctx, id, a)
}

// RemoveAccount deletes an account and the organisations only it is in, in
// the same way. Operators only.
func (s *Service) RemoveAccount(ctx context.Context, by Caller, id, reason string) error {
	a, err := s.accountAction(by, AccountRemoved, id, reason)
	if err != nil {
		return err
	}
	if s.opts.Projects == nil {
		return fmt.Errorf("%w: IDENTITY_FLAGS_URL isn't set", ErrRemovalUnfinished)
	}
	alone, err := s.store.StartRemovingAccount(ctx, id)
	if err != nil {
		return err
	}
	for _, org := range alone {
		oa, err := s.organisationAction(by, OrganisationRemoved, org, reason)
		if err != nil {
			return err
		}
		if err := s.finishRemoving(ctx, org, oa); err != nil {
			return err
		}
	}
	return s.store.RemoveAccount(ctx, id, a)
}
