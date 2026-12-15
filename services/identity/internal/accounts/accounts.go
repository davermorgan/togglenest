// Package accounts holds the identity service's rules: who has joined, the
// organisations they belong to, and the invite codes that let people join
// while sign-up is by invitation (ADR 0006). Storage is behind Store.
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
	// Owner made the organisation.
	Owner Role = "owner"
	// Member was added to it. Nobody can be yet: adding members comes later.
	Member Role = "member"
)

// Account is someone who has joined. Its ID is their sub from the identity
// provider, which the gateway passes on as the caller.
type Account struct {
	ID          string
	DisplayName string
	CreatedAt   time.Time
}

// Organisation owns projects and flags (the flags service). Every account
// gets one when it joins.
type Organisation struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
}

// Membership is an account's place in an organisation.
type Membership struct {
	OrganisationID   uuid.UUID
	OrganisationName string
	AccountID        string
	Role             Role
	CreatedAt        time.Time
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
}

// Joining is everything made when someone joins, saved together.
type Joining struct {
	Account      Account
	Organisation Organisation
	Membership   Membership
	// InviteCode is the normalised code to use up, or "" for none. The store
	// uses it only if it's unused and unexpired at Account.CreatedAt.
	InviteCode string
}

// Page is a page of a list, newest first.
type Page[T any] struct {
	Items      []T
	NextCursor string // "" on the last page
}

// Store keeps accounts, organisations, memberships and invite codes.
type Store interface {
	// Account returns ErrNotJoined if there's no such account.
	Account(ctx context.Context, id string) (Account, error)
	// Memberships lists an account's organisations, oldest first.
	Memberships(ctx context.Context, accountID string) ([]Membership, error)
	// Membership returns ErrNotMember if the account isn't in the organisation.
	Membership(ctx context.Context, organisationID uuid.UUID, accountID string) (Membership, error)
	// Join saves the account, its organisation and membership, and uses up
	// the invite code, all or nothing. It returns ErrAlreadyJoined if the
	// account exists, and ErrInviteInvalid if the code can't be used.
	Join(ctx context.Context, j Joining) error
	// CreateInviteCode saves a new code. It returns ErrCodeTaken if the code
	// exists, which is vanishingly rare.
	CreateInviteCode(ctx context.Context, code InviteCode) error
	// InviteCodes lists codes newest first. A cursor the store didn't make
	// is ErrInvalidCursor.
	InviteCodes(ctx context.Context, limit int, cursor string) (Page[InviteCode], error)
}

var (
	ErrNotJoined      = errors.New("not joined")
	ErrAlreadyJoined  = errors.New("already joined")
	ErrNotMember      = errors.New("not a member")
	ErrInviteRequired = errors.New("an invite code is required")
	ErrInviteInvalid  = errors.New("the invite code can't be used")
	ErrNotOperator    = errors.New("not an operator")
	ErrCodeTaken      = errors.New("invite code already exists")
	ErrInvalidCursor  = errors.New("invalid cursor")
)
