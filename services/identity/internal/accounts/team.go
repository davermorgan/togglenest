package accounts

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Who's in an organisation, and inviting people to it (ADR 0028).

// DefaultTeamInviteDays is how long a team invite lasts unless asked otherwise.
const DefaultTeamInviteDays = 7

// owner returns nil if the caller owns the organisation,
// ErrNotOwner if they're only a member, and ErrNotMember if they aren't in it.
func (s *Service) owner(ctx context.Context, caller string, organisationID uuid.UUID) error {
	m, err := s.store.Membership(ctx, organisationID, caller)
	if err != nil {
		return err
	}
	if m.Role != Owner {
		return ErrNotOwner
	}
	return nil
}

// ownerToChange is owner, for changing the organisation:
// ErrOrganisationSuspended if nobody may.
func (s *Service) ownerToChange(ctx context.Context, caller string, organisationID uuid.UUID) error {
	m, err := s.store.Membership(ctx, organisationID, caller)
	switch {
	case err != nil:
		return err
	case m.Role != Owner:
		return ErrNotOwner
	case s.Stopped(m.OrganisationStanding):
		return ErrOrganisationSuspended
	}
	return nil
}

// Members lists who's in an organisation the caller is in.
func (s *Service) Members(ctx context.Context, caller string, organisationID uuid.UUID) ([]OrganisationMember, error) {
	if _, err := s.store.Membership(ctx, organisationID, caller); err != nil {
		return nil, err
	}
	return s.store.Members(ctx, organisationID)
}

// ChangeRole changes a member's role. Owners only.
func (s *Service) ChangeRole(ctx context.Context, caller string, organisationID uuid.UUID, memberID string, role Role) (OrganisationMember, error) {
	if err := s.ownerToChange(ctx, caller, organisationID); err != nil {
		return OrganisationMember{}, err
	}
	return s.store.ChangeRole(ctx, organisationID, memberID, role)
}

// RemoveMember takes a member out of an organisation: anyone if the caller is
// an owner, or only themselves otherwise. left reports that it was the caller.
func (s *Service) RemoveMember(ctx context.Context, caller string, organisationID uuid.UUID, memberID string) (left bool, err error) {
	m, err := s.store.Membership(ctx, organisationID, caller)
	if err != nil {
		return false, err
	}
	left = m.ID == memberID
	if !left && m.Role != Owner {
		return false, ErrNotOwner
	}
	// Leaving is always allowed, unless it's being deleted.
	if st := m.OrganisationStanding; st.Removing || !left && s.Stopped(st) {
		return false, ErrOrganisationSuspended
	}
	return left, s.store.RemoveMember(ctx, organisationID, memberID)
}

// TeamInviteInput is what an owner gives to invite someone.
type TeamInviteInput struct {
	Role Role
	Note string
	// ExpiresInDays defaults to DefaultTeamInviteDays.
	ExpiresInDays int
}

// CreateTeamInvite makes an invite for one person. Owners only.
func (s *Service) CreateTeamInvite(ctx context.Context, caller string, organisationID uuid.UUID, in TeamInviteInput) (TeamInvite, error) {
	if err := s.ownerToChange(ctx, caller, organisationID); err != nil {
		return TeamInvite{}, err
	}
	if in.ExpiresInDays <= 0 {
		in.ExpiresInDays = DefaultTeamInviteDays
	}
	id, err := uuid.NewV7()
	if err != nil {
		return TeamInvite{}, err
	}
	now := s.opts.Now().UTC()
	i := TeamInvite{
		ID:             id,
		OrganisationID: organisationID,
		Role:           in.Role,
		Note:           strings.TrimSpace(in.Note),
		CreatedBy:      caller,
		CreatedAt:      now,
		ExpiresAt:      now.AddDate(0, 0, in.ExpiresInDays),
	}
	err = withNewCode(func(c string) error {
		i.Code = c
		return s.store.CreateTeamInvite(ctx, i, s.opts.MaxMembers)
	})
	if err != nil {
		return TeamInvite{}, fmt.Errorf("create team invite: %w", err)
	}
	return i, nil
}

// TeamInvites lists the invites waiting to be used. Owners only.
func (s *Service) TeamInvites(ctx context.Context, caller string, organisationID uuid.UUID) ([]TeamInvite, error) {
	if err := s.owner(ctx, caller, organisationID); err != nil {
		return nil, err
	}
	return s.store.TeamInvites(ctx, organisationID, s.opts.Now().UTC())
}

// WithdrawTeamInvite deletes an invite, so it can't be used. Owners only.
func (s *Service) WithdrawTeamInvite(ctx context.Context, caller string, organisationID, inviteID uuid.UUID) error {
	if err := s.owner(ctx, caller, organisationID); err != nil {
		return err
	}
	return s.store.DeleteTeamInvite(ctx, organisationID, inviteID)
}

// AcceptTeamInvite adds the caller, who has already joined, to the invite's
// organisation.
func (s *Service) AcceptTeamInvite(ctx context.Context, caller, code string) (Membership, error) {
	if _, err := s.store.Account(ctx, caller); err != nil {
		return Membership{}, err
	}
	code = NormaliseCode(code)
	if code == "" {
		return Membership{}, ErrInviteInvalid
	}
	return s.store.AcceptTeamInvite(ctx, caller, code, s.opts.Now().UTC(), s.opts.MaxMembers)
}
