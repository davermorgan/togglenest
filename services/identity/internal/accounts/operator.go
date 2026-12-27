package accounts

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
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

// InviteCodeCreated: they made an invite code.
const InviteCodeCreated ActionName = "invite_code_created"

// InviteCodeTarget is an invite code, by its code as shown.
const InviteCodeTarget = "invite_code"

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
