// Package accounts holds the identity service's rules: who has joined, the
// organisations they belong to and who else is in them (ADR 0028), and the
// invite codes that let people join while sign-up is by invitation (ADR
// 0006). Storage is behind Store.
package accounts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Role is what a member can do in an organisation.
type Role string

const (
	// Owner can do what a member can, and look after who's in it. There's
	// always at least one.
	Owner Role = "owner"
	// Member can do everything with the organisation's projects.
	Member Role = "member"
)

// Account is someone who has joined. Its ID is their sub from the identity
// provider, which the gateway passes on as the caller.
type Account struct {
	ID          string
	DisplayName string
	CreatedAt   time.Time
	Standing
}

// Organisation owns projects and flags (the flags service). Every account
// gets one when it joins.
type Organisation struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	Standing
}

// Standing is whether operators have stopped an account being used, or an
// organisation being changed (ADR 0030).
type Standing struct {
	// Suspension is nil if there's none. It may have ended: see Stopped.
	Suspension *Suspension
	// Removing is set when deleting it starts, so nothing is added to it
	// meanwhile. It's never unset: deleting it has to be finished.
	Removing bool
}

// Suspension is why an operator stopped something, for those it stops to
// see, and when it ends by itself, if it does.
type Suspension struct {
	Reason string
	Until  *time.Time
}

// Suspended returns the suspension if it hasn't ended by now, or nil.
func (s Standing) Suspended(now time.Time) *Suspension {
	if s.Suspension == nil || s.Suspension.Until != nil && !s.Suspension.Until.After(now) {
		return nil
	}
	return s.Suspension
}

// Stopped reports whether it's suspended at now, or being deleted.
func (s Standing) Stopped(now time.Time) bool { return s.Removing || s.Suspended(now) != nil }

// Membership is an account's place in an organisation.
type Membership struct {
	// ID is made by the store, and safe to show other members: unlike the
	// AccountID, it isn't the person's sub.
	ID               string
	OrganisationID   uuid.UUID
	OrganisationName string
	// OrganisationStanding is the organisation's, not the member's.
	OrganisationStanding Standing
	AccountID            string
	Role                 Role
	CreatedAt            time.Time
	// OperatorMadeOwnerAt is when an operator made them an owner, if one did
	// and they still are.
	OperatorMadeOwnerAt *time.Time
}

// InviteCode lets one person join while sign-up is by invitation. Code is
// stored normalised (see NormaliseCode), and shown with FormatCode.
type InviteCode struct {
	Code      string
	Note      string
	CreatedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	UsedBy    string
	// UsedByName is UsedBy's display name, in lists.
	UsedByName string
	RevokedAt  *time.Time
}

// InviteCodeState is where a code has got to.
type InviteCodeState string

const (
	CodeUnused  InviteCodeState = "unused"
	CodeUsed    InviteCodeState = "used"
	CodeExpired InviteCodeState = "expired"
	CodeRevoked InviteCodeState = "revoked"
)

// InviteCodeFilter chooses codes. Its zero value is all of them.
type InviteCodeFilter struct {
	// State at Now, or "" for any.
	State InviteCodeState
	Now   time.Time
	// Note is how the note starts, ignoring case and accents.
	Note string
}

// Joined is how invite codes turned into people.
type Joined struct {
	Codes, Joined int
	// OrganisationIDs are those made for the latest MaxJoined who joined,
	// if they're still in them.
	OrganisationIDs []uuid.UUID
}

// MaxJoined is how many people Joined lists the organisations of.
const MaxJoined = 1000

// OrganisationMember is a membership as other members see it.
type OrganisationMember struct {
	Membership
	DisplayName string
}

// TeamInvite lets one person join an organisation, and Togglenest itself if
// they haven't yet (ADR 0028). Code is stored normalised, like an
// InviteCode's. Using an invite deletes it.
type TeamInvite struct {
	ID             uuid.UUID
	OrganisationID uuid.UUID
	Code           string
	Role           Role
	Note           string
	CreatedBy      string
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

// Limits on an organisation, so neither list needs pages (ADR 0028). A
// deployment can set a lower limit on members: Options.MaxMembers.
const (
	MaxMembers     = 100
	MaxTeamInvites = 20
)

// Joining is everything made when someone joins, saved together.
type Joining struct {
	Account      Account
	Organisation Organisation
	Membership   Membership
	// InviteCode is the normalised code to use up, or "" for none: a team
	// invite's or an invite code. The store uses it only if it's unused and
	// unexpired at Account.CreatedAt.
	InviteCode string
	// MaxMembers is how many a team invite's organisation may have.
	MaxMembers int
}

// Page is a page of a list, newest first.
type Page[T any] struct {
	Items      []T
	NextCursor string // "" on the last page
}

// Store keeps accounts, organisations, memberships and invite codes.
type Store interface {
	// Ping is nil if the database answers.
	Ping(ctx context.Context) error
	// Account returns ErrNotJoined if there's no such account.
	Account(ctx context.Context, id string) (Account, error)
	// Memberships lists an account's organisations, oldest first.
	Memberships(ctx context.Context, accountID string) ([]Membership, error)
	// Membership returns ErrNotMember if the account isn't in the organisation.
	Membership(ctx context.Context, organisationID uuid.UUID, accountID string) (Membership, error)
	// Join saves the account, its organisation and membership, and uses up
	// the code, all or nothing. If the code is a team invite, the account
	// joins that organisation too, and Join returns that membership;
	// otherwise nil. It returns ErrAlreadyJoined if the account exists,
	// ErrInviteInvalid if the code can't be used, and AcceptTeamInvite's
	// other errors.
	Join(ctx context.Context, j Joining) (*Membership, error)

	// Members lists who's in an organisation, longest-standing first.
	Members(ctx context.Context, organisationID uuid.UUID) ([]OrganisationMember, error)
	// ChangeRole returns ErrNotMember if there's no such membership in the
	// organisation, and ErrLastOwner if it would leave no owner. When an
	// owner stops being one, every waiting team invite is deleted: they
	// could have copied the codes.
	ChangeRole(ctx context.Context, organisationID uuid.UUID, memberID string, role Role) (OrganisationMember, error)
	// RemoveMember has the same errors as ChangeRole, and deletes waiting
	// team invites in the same way.
	RemoveMember(ctx context.Context, organisationID uuid.UUID, memberID string) error

	// CreateTeamInvite saves a new invite. It returns ErrTooManyInvites if
	// MaxTeamInvites are waiting at its CreatedAt, ErrOrganisationFull if
	// the members and the invites waiting come to maxMembers, and
	// ErrCodeTaken.
	CreateTeamInvite(ctx context.Context, i TeamInvite, maxMembers int) error
	// TeamInvites lists the invites that can still be used at now, newest
	// first.
	TeamInvites(ctx context.Context, organisationID uuid.UUID, now time.Time) ([]TeamInvite, error)
	// DeleteTeamInvite returns ErrNoTeamInvite if there isn't one.
	DeleteTeamInvite(ctx context.Context, organisationID, inviteID uuid.UUID) error
	// AcceptTeamInvite uses up the invite and makes the membership, all or
	// nothing. It returns ErrInviteInvalid, ErrAlreadyMember,
	// ErrOrganisationFull or ErrOrganisationSuspended.
	AcceptTeamInvite(ctx context.Context, accountID, code string, at time.Time, maxMembers int) (Membership, error)

	// CreateInviteCodes saves new codes and the operator's actions, all or
	// nothing. It returns ErrCodeTaken if a code exists, which is
	// vanishingly rare.
	CreateInviteCodes(ctx context.Context, codes []InviteCode, actions []Action) error
	// RevokeInviteCode stops an unused code from working from the action's
	// time and saves the action, all or nothing. It returns ErrNoInviteCode,
	// or ErrInviteSpent if the code no longer works anyway.
	RevokeInviteCode(ctx context.Context, code string, action Action) (InviteCode, error)
	// Joined counts the codes whose note starts with note, and who used them.
	Joined(ctx context.Context, note string) (Joined, error)
	// Actions lists what operators did, newest first. A cursor the store
	// didn't make is ErrInvalidCursor.
	Actions(ctx context.Context, limit int, cursor string) (Page[RecordedAction], error)
	// FindAccounts lists accounts by name: those whose name starts with
	// search, ignoring case and accents, or the one whose ID it is.
	FindAccounts(ctx context.Context, search string, limit int, cursor string) (Page[Account], error)
	// CodeUsedBy returns the invite code an account joined with, or nil.
	CodeUsedBy(ctx context.Context, accountID string) (*InviteCode, error)
	// FindOrganisations is FindAccounts for organisations.
	FindOrganisations(ctx context.Context, search string, limit int, cursor string) (Page[Organisation], error)
	// Organisation returns ErrNotMember if there's no such organisation.
	Organisation(ctx context.Context, id uuid.UUID) (Organisation, error)
	// MakeOwner makes a member an owner and saves the operator's action, all
	// or nothing. It returns ErrNotMember, and ErrAlreadyOwner.
	MakeOwner(ctx context.Context, organisationID uuid.UUID, memberID string, action Action) error
	// SuspendAccount sets an account's suspension, or lifts it if it's nil,
	// and saves the action, all or nothing. It returns ErrNotJoined, and
	// ErrNotSuspended if there's none to lift at the action's time.
	SuspendAccount(ctx context.Context, id string, to *Suspension, action Action) error
	// SuspendOrganisation is SuspendAccount for an organisation, returning
	// ErrNotMember if there isn't one.
	SuspendOrganisation(ctx context.Context, id uuid.UUID, to *Suspension, action Action) error
	// StartRemovingOrganisation marks it as Removing, or returns ErrNotMember.
	StartRemovingOrganisation(ctx context.Context, id uuid.UUID) error
	// RemoveOrganisation deletes it, who's in it and its invites, and saves
	// the action, all or nothing. It returns ErrNotMember.
	RemoveOrganisation(ctx context.Context, id uuid.UUID, action Action) error
	// StartRemovingAccount marks the account, and the organisations only it
	// is in, as Removing, and returns those organisations. It returns
	// ErrNotJoined, and ErrLastOwner if an organisation with other people in
	// it would have no owner; then it changes nothing.
	StartRemovingAccount(ctx context.Context, id string) ([]uuid.UUID, error)
	// RemoveAccount deletes the account, takes it out of its organisations,
	// forgets that it used an invite code, and saves the action, all or
	// nothing. It has StartRemovingAccount's errors.
	RemoveAccount(ctx context.Context, id string, action Action) error
	// CurrentNotices returns those that have started and not ended, for
	// everyone or one of the organisations, that the account hasn't
	// dismissed, newest first.
	CurrentNotices(ctx context.Context, account string, organisations []uuid.UUID, at time.Time) ([]Notice, error)
	// DismissNotice returns ErrNoNotice if there isn't one.
	DismissNotice(ctx context.Context, account string, id uuid.UUID, at time.Time) error
	// LatestNotices returns the latest MostNotices, newest first.
	LatestNotices(ctx context.Context) ([]Notice, error)
	// CreateNotice saves the notice and the action, all or nothing.
	CreateNotice(ctx context.Context, n Notice, action Action) error
	// ChangeNotice saves what to makes of the notice, and the action, all or
	// nothing. It returns ErrNoNotice, or ErrNoticeEnded at the action's time.
	ChangeNotice(ctx context.Context, id uuid.UUID, to func(Notice) NoticeContent, action Action) (Notice, error)
	// InviteCodes lists codes newest first. A cursor the store didn't make
	// is ErrInvalidCursor.
	InviteCodes(ctx context.Context, filter InviteCodeFilter, limit int, cursor string) (Page[InviteCode], error)
}

var (
	ErrNotJoined      = errors.New("not joined")
	ErrAlreadyJoined  = errors.New("already joined")
	ErrNotMember      = errors.New("not a member")
	ErrInviteRequired = errors.New("an invite code is required")
	ErrInviteInvalid  = errors.New("the invite code can't be used")
	ErrNotOperator    = errors.New("not an operator")
	ErrStepUp         = errors.New("an operator has to sign in more strongly")
	ErrCodeTaken      = errors.New("invite code already exists")
	ErrNoInviteCode   = errors.New("no such invite code")
	ErrInviteSpent    = errors.New("the invite code is used, revoked or expired")
	ErrInvalidCursor  = errors.New("invalid cursor")

	// ErrAccountSuspended and ErrOrganisationSuspended: operators have
	// stopped it, or are deleting it (ADR 0030).
	ErrAccountSuspended      = errors.New("the caller's account is suspended")
	ErrOrganisationSuspended = errors.New("the organisation is suspended")
	ErrNotSuspended          = errors.New("not suspended")
	ErrUntilPast             = errors.New("the suspension would already have ended")
	ErrIsOperator            = errors.New("they run the deployment")
	ErrRemovalUnfinished     = errors.New("the flags service hasn't deleted its part")

	ErrNotOwner         = errors.New("not an owner of the organisation")
	ErrLastOwner        = errors.New("the organisation's only owner")
	ErrAlreadyOwner     = errors.New("already an owner of the organisation")
	ErrAlreadyMember    = errors.New("already in the organisation")
	ErrOrganisationFull = errors.New("the organisation is full")
	ErrTooManyInvites   = errors.New("too many team invites are waiting")
	ErrNoTeamInvite     = errors.New("no such team invite")
)
