package accounts

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/about"
)

// SignUp says who may join.
type SignUp string

const (
	// ByInvite: only with an invite code, or as an operator. The hosted
	// service's beta.
	ByInvite SignUp = "invite"
	// Open: anyone who can sign in with the identity provider.
	Open SignUp = "open"
)

// Options configure a Service.
type Options struct {
	SignUp SignUp
	// Operators are the subs of the accounts that run the deployment: they
	// can always join, and they make invite codes.
	Operators []string
	// OperatorACR is the acr values that are strong enough for operator
	// operations (ADR 0029). Any sign-in will do if it's empty.
	OperatorACR []string
	// MaxMembers is how many people an organisation can have, counting team
	// invites that are waiting; the constant MaxMembers if 0.
	MaxMembers int
	// Projects deletes what organisations have in the flags service. Without
	// it, nothing can be removed.
	Projects Projects
	// About, SDKURL and Links are only for operators to see (ADR 0034).
	About  about.Service
	SDKURL string
	Links  []Link
	// Now is the clock; time.Now if nil.
	Now func() time.Time
}

// Service applies the rules on top of a Store.
type Service struct {
	store Store
	opts  Options
}

func NewService(store Store, opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.MaxMembers == 0 {
		opts.MaxMembers = MaxMembers
	}
	if opts.SignUp == "" {
		opts.SignUp = ByInvite
	}
	return &Service{store: store, opts: opts}
}

// IsOperator reports whether the caller runs this deployment.
func (s *Service) IsOperator(caller string) bool {
	return caller != "" && slices.Contains(s.opts.Operators, caller)
}

// Me returns the caller's account and organisations, or ErrNotJoined.
func (s *Service) Me(ctx context.Context, caller string) (Account, []Membership, error) {
	a, err := s.store.Account(ctx, caller)
	if err != nil {
		return Account{}, nil, err
	}
	ms, err := s.store.Memberships(ctx, caller)
	if err != nil {
		return Account{}, nil, err
	}
	return a, ms, nil
}

// JoinInput is what someone joining gives.
type JoinInput struct {
	DisplayName string
	// OrganisationName defaults to DisplayName.
	OrganisationName string
	// InviteCode is an invite code or a team invite's code.
	InviteCode string
}

// Join makes the caller's account and its organisation, which they own. With
// a team invite they join that organisation too, listed first.
func (s *Service) Join(ctx context.Context, caller string, in JoinInput) (Account, []Membership, error) {
	name := strings.TrimSpace(in.DisplayName)
	orgName := strings.TrimSpace(in.OrganisationName)
	if orgName == "" {
		orgName = name
	}
	// A code that's given has to work, even where none is needed: someone
	// whose team invite has expired should find out.
	code := NormaliseCode(in.InviteCode)
	if code == "" && s.opts.SignUp == ByInvite && !s.IsOperator(caller) {
		return Account{}, nil, ErrInviteRequired
	}

	now := s.opts.Now().UTC()
	orgID, err := uuid.NewV7()
	if err != nil {
		return Account{}, nil, err
	}
	j := Joining{
		Account:      Account{ID: caller, DisplayName: name, CreatedAt: now},
		Organisation: Organisation{ID: orgID, Name: orgName, CreatedAt: now},
		Membership:   Membership{OrganisationID: orgID, OrganisationName: orgName, AccountID: caller, Role: Owner, CreatedAt: now},
		InviteCode:   code,
		MaxMembers:   s.opts.MaxMembers,
	}
	if code != "" {
		// Memberships are listed oldest first. If the code is a team
		// invite's, the team comes before their own, empty organisation.
		j.Membership.CreatedAt = now.Add(time.Millisecond)
	}
	team, err := s.store.Join(ctx, j)
	if err != nil {
		return Account{}, nil, err
	}
	if team != nil {
		return j.Account, []Membership{*team, j.Membership}, nil
	}
	return j.Account, []Membership{j.Membership}, nil
}

// Membership returns the caller's membership of an organisation, or
// ErrNotMember.
func (s *Service) Membership(ctx context.Context, caller string, organisationID uuid.UUID) (Membership, error) {
	return s.store.Membership(ctx, organisationID, caller)
}

// DefaultInviteDays is how long an invite code lasts unless asked otherwise.
const DefaultInviteDays = 14

// CreateInviteCodes makes codes that each let one person join. Operators
// only.
func (s *Service) CreateInviteCodes(ctx context.Context, by Caller, count int, note string, expiresInDays int) ([]InviteCode, error) {
	if err := s.CheckOperator(by); err != nil {
		return nil, err
	}
	if expiresInDays <= 0 {
		expiresInDays = DefaultInviteDays
	}
	now := s.opts.Now().UTC()
	codes, actions := make([]InviteCode, count), make([]Action, count)
	err := retryCodes(func() error {
		for i := range codes {
			c := newCode()
			codes[i] = InviteCode{
				Code: c, Note: strings.TrimSpace(note), CreatedBy: by.ID,
				CreatedAt: now, ExpiresAt: now.AddDate(0, 0, expiresInDays),
			}
			var err error
			if actions[i], err = newAction(by, InviteCodeCreated, Target{Type: InviteCodeTarget, ID: FormatCode(c)}, "", now); err != nil {
				return err
			}
		}
		return s.store.CreateInviteCodes(ctx, codes, actions)
	})
	if err != nil {
		return nil, fmt.Errorf("create invite codes: %w", err)
	}
	return codes, nil
}

// withNewCode calls save with a new code, again if it's taken.
func withNewCode(save func(code string) error) error {
	return retryCodes(func() error { return save(newCode()) })
}

// retryCodes calls save, which makes new codes. A clash is vanishingly rare
// (30^12 codes), but it tries again if save returns ErrCodeTaken.
func retryCodes(save func() error) error {
	var err error
	for range 3 {
		if err = save(); !errors.Is(err, ErrCodeTaken) {
			return err
		}
	}
	return err
}

// InviteCodes lists invite codes, newest first. Operators only.
func (s *Service) InviteCodes(ctx context.Context, by Caller, state InviteCodeState, note string, limit int, cursor string) (Page[InviteCode], error) {
	if err := s.CheckOperator(by); err != nil {
		return Page[InviteCode]{}, err
	}
	return s.store.InviteCodes(ctx, InviteCodeFilter{State: state, Note: strings.TrimSpace(note), Now: s.opts.Now().UTC()}, limit, cursor)
}

// codeAlphabet has no 0/O, 1/I/L or U, so codes read out loud or retyped
// survive: 30 characters, so 12 of them are about 59 bits.
const codeAlphabet = "ABCDEFGHJKMNPQRSTVWXYZ23456789"

const codeLength = 12

func newCode() string {
	code := make([]byte, 0, codeLength)
	buf := make([]byte, 16)
	for len(code) < codeLength {
		_, _ = rand.Read(buf)
		for _, b := range buf {
			// 240 is the largest multiple of 30 under 256: anything above
			// it would make some characters likelier than others.
			if b < 240 && len(code) < codeLength {
				code = append(code, codeAlphabet[int(b)%len(codeAlphabet)])
			}
		}
	}
	return string(code)
}

// NormaliseCode turns a typed code into the stored form: upper case, without
// spaces or dashes. It returns "" if nothing is left.
func NormaliseCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, code)
}

// FormatCode shows a stored code in groups of four, like KX7Q-M2PD-9WHF.
func FormatCode(code string) string {
	var b strings.Builder
	for i, r := range code {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return b.String()
}
