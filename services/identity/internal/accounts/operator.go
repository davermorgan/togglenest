package accounts

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/about"
)

// What operators can do, and the record of what they did (ADR 0029).

// Caller is who's asking, and how strongly they signed in.
type Caller struct {
	ID string
	// ACR is the token's acr, or "" if it doesn't say.
	ACR string
}

// CheckOperator returns ErrNotOperator unless the caller runs the deployment,
// and ErrStepUp if they do but didn't sign in strongly enough.
func (s *Service) CheckOperator(by Caller) error {
	if !s.IsOperator(by.ID) {
		return ErrNotOperator
	}
	if len(s.opts.OperatorACR) > 0 && !slices.Contains(s.opts.OperatorACR, by.ACR) {
		return ErrStepUp
	}
	return nil
}

// OperatorACR is what a caller who gets ErrStepUp has to sign in with: any
// one of these.
func (s *Service) OperatorACR() []string { return s.opts.OperatorACR }

// ActionName says what an operator did.
type ActionName string

const (
	// InviteCodeCreated: they made an invite code.
	InviteCodeCreated ActionName = "invite_code_created"
	// InviteCodeRevoked: they stopped an invite code from working.
	InviteCodeRevoked ActionName = "invite_code_revoked"
	// OwnerMade: they made a member an owner of their organisation.
	OwnerMade ActionName = "owner_made"
	// AccountSuspended, AccountLifted and AccountRemoved are what they did to
	// an account, and the same for an organisation.
	AccountSuspended      ActionName = "account_suspended"
	AccountLifted         ActionName = "account_lifted"
	AccountRemoved        ActionName = "account_removed"
	OrganisationSuspended ActionName = "organisation_suspended"
	OrganisationLifted    ActionName = "organisation_lifted"
	OrganisationRemoved   ActionName = "organisation_removed"
	// NoticeCreated, NoticeChanged and NoticeEnded are what they posted.
	NoticeCreated ActionName = "notice_created"
	NoticeChanged ActionName = "notice_changed"
	NoticeEnded   ActionName = "notice_ended"
)

const (
	// InviteCodeTarget is an invite code, by its code as shown.
	InviteCodeTarget = "invite_code"
	// MemberTarget is a membership, by its organisation's ID and its own.
	MemberTarget = "member"
	// AccountTarget is an account, by its ID.
	AccountTarget = "account"
	// OrganisationTarget is an organisation, by its ID.
	OrganisationTarget = "organisation"
	// NoticeTarget is a notice, by its ID.
	NoticeTarget = "notice"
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

// RecordedAction is an action with its operator's display name, or "" if they
// have no account.
type RecordedAction struct {
	Action
	OperatorName string
}

// ActionsKeptFor is how long the record keeps an action.
const ActionsKeptFor = 365 * 24 * time.Hour

func newAction(by Caller, name ActionName, target Target, reason string, at time.Time) (Action, error) {
	id, err := uuid.NewV7()
	return Action{ID: id, OperatorID: by.ID, Name: name, Target: target, Reason: reason, At: at}, err
}

// Actions lists what operators did, newest first. Operators only.
func (s *Service) Actions(ctx context.Context, by Caller, limit int, cursor string) (Page[RecordedAction], error) {
	if err := s.CheckOperator(by); err != nil {
		return Page[RecordedAction]{}, err
	}
	return s.store.Actions(ctx, limit, cursor)
}

// FindAccounts lists accounts by name, starting with search, or the one
// whose ID it is. Operators only.
func (s *Service) FindAccounts(ctx context.Context, by Caller, search string, limit int, cursor string) (Page[Account], error) {
	if err := s.CheckOperator(by); err != nil {
		return Page[Account]{}, err
	}
	return s.store.FindAccounts(ctx, strings.TrimSpace(search), limit, cursor)
}

// FoundAccount is an account as operators see it.
type FoundAccount struct {
	Account
	Operator    bool
	Memberships []Membership
	// InviteCode is what they joined with, or nil.
	InviteCode *InviteCode
}

// AnyAccount returns someone's account, or ErrNotJoined. Operators only.
func (s *Service) AnyAccount(ctx context.Context, by Caller, id string) (FoundAccount, error) {
	if err := s.CheckOperator(by); err != nil {
		return FoundAccount{}, err
	}
	a, err := s.store.Account(ctx, id)
	if err != nil {
		return FoundAccount{}, err
	}
	ms, err := s.store.Memberships(ctx, id)
	if err != nil {
		return FoundAccount{}, err
	}
	code, err := s.store.CodeUsedBy(ctx, id)
	if err != nil {
		return FoundAccount{}, err
	}
	return FoundAccount{Account: a, Operator: s.IsOperator(id), Memberships: ms, InviteCode: code}, nil
}

// FindOrganisations is FindAccounts for organisations. Operators only.
func (s *Service) FindOrganisations(ctx context.Context, by Caller, search string, limit int, cursor string) (Page[Organisation], error) {
	if err := s.CheckOperator(by); err != nil {
		return Page[Organisation]{}, err
	}
	return s.store.FindOrganisations(ctx, strings.TrimSpace(search), limit, cursor)
}

// AnyOrganisation returns an organisation and who's in it, or ErrNotMember
// if there isn't one. Operators only.
func (s *Service) AnyOrganisation(ctx context.Context, by Caller, id uuid.UUID) (Organisation, []OrganisationMember, error) {
	if err := s.CheckOperator(by); err != nil {
		return Organisation{}, nil, err
	}
	o, err := s.store.Organisation(ctx, id)
	if err != nil {
		return Organisation{}, nil, err
	}
	ms, err := s.store.Members(ctx, id)
	return o, ms, err
}

// MakeOwner makes a member an owner, for an organisation that has lost its
// own. The owners it has stay owners. Operators only.
func (s *Service) MakeOwner(ctx context.Context, by Caller, organisationID uuid.UUID, memberID, reason string) error {
	if err := s.CheckOperator(by); err != nil {
		return err
	}
	action, err := newAction(by, OwnerMade, Target{Type: MemberTarget, ID: organisationID.String() + "/" + memberID}, strings.TrimSpace(reason), s.opts.Now().UTC())
	if err != nil {
		return err
	}
	return s.store.MakeOwner(ctx, organisationID, memberID, action)
}

// RevokeInviteCode stops an unused code from working. Operators only.
func (s *Service) RevokeInviteCode(ctx context.Context, by Caller, code, reason string) (InviteCode, error) {
	if err := s.CheckOperator(by); err != nil {
		return InviteCode{}, err
	}
	code = NormaliseCode(code)
	action, err := newAction(by, InviteCodeRevoked, Target{Type: InviteCodeTarget, ID: FormatCode(code)}, strings.TrimSpace(reason), s.opts.Now().UTC())
	if err != nil {
		return InviteCode{}, err
	}
	return s.store.RevokeInviteCode(ctx, code, action)
}

// Joined counts invite codes whose note starts with note, and who joined
// with them. Operators only.
func (s *Service) Joined(ctx context.Context, by Caller, note string) (Joined, error) {
	if err := s.CheckOperator(by); err != nil {
		return Joined{}, err
	}
	return s.store.Joined(ctx, strings.TrimSpace(note))
}

// Link is to a tool that watches the deployment.
type Link struct {
	Name, URL string
}

// Deployment is what's running and how it's set up, for operators to see.
type Deployment struct {
	About             about.Service
	DatabaseReachable bool
	SignUp            SignUp
	MaxMembers        int
	SDKURL            string
	Links             []Link
}

// Deployment returns the deployment's settings, and whether the database
// answers. Operators only.
func (s *Service) Deployment(ctx context.Context, by Caller) (Deployment, error) {
	if err := s.CheckOperator(by); err != nil {
		return Deployment{}, err
	}
	return Deployment{
		About: s.opts.About, DatabaseReachable: about.Reachable(ctx, s.store.Ping),
		SignUp: s.opts.SignUp, MaxMembers: s.opts.MaxMembers, SDKURL: s.opts.SDKURL, Links: s.opts.Links,
	}, nil
}
