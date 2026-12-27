package accounts_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// fakeStore is an in-memory accounts.Store, with the same rules as the
// MongoDB one (whose integration tests are in package httpapi).
type fakeStore struct {
	mu       sync.Mutex
	accounts map[string]accounts.Account
	members  []accounts.Membership
	codes    map[string]accounts.InviteCode
	invites  []accounts.TeamInvite
	actions  []accounts.Action
	fail     error // returned by every call when set
}

func newFakeStore() *fakeStore {
	return &fakeStore{accounts: map[string]accounts.Account{}, codes: map[string]accounts.InviteCode{}}
}

func (f *fakeStore) Account(_ context.Context, id string) (accounts.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return accounts.Account{}, f.fail
	}
	a, ok := f.accounts[id]
	if !ok {
		return accounts.Account{}, accounts.ErrNotJoined
	}
	return a, nil
}

func (f *fakeStore) Memberships(_ context.Context, accountID string) ([]accounts.Membership, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []accounts.Membership
	for _, m := range f.members {
		if m.AccountID == accountID {
			out = append(out, m)
		}
	}
	return out, f.fail
}

func (f *fakeStore) Membership(_ context.Context, org uuid.UUID, accountID string) (accounts.Membership, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.members {
		if m.AccountID == accountID && m.OrganisationID == org {
			return m, nil
		}
	}
	return accounts.Membership{}, accounts.ErrNotMember
}

func (f *fakeStore) Join(_ context.Context, j accounts.Joining) (*accounts.Membership, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	if _, ok := f.accounts[j.Account.ID]; ok {
		return nil, accounts.ErrAlreadyJoined
	}
	var team *accounts.Membership
	if j.InviteCode != "" {
		if m, err := f.accept(j.Account.ID, j.InviteCode, j.Account.CreatedAt); err == nil {
			team = &m
		} else if !errors.Is(err, accounts.ErrInviteInvalid) {
			return nil, err
		} else {
			c, ok := f.codes[j.InviteCode]
			if !ok || c.UsedAt != nil || !j.Account.CreatedAt.Before(c.ExpiresAt) {
				return nil, accounts.ErrInviteInvalid
			}
			at := j.Account.CreatedAt
			c.UsedAt, c.UsedBy = &at, j.Account.ID
			f.codes[j.InviteCode] = c
		}
	}
	f.accounts[j.Account.ID] = j.Account
	j.Membership.ID = uuid.NewString()
	f.members = append(f.members, j.Membership)
	return team, nil
}

func (f *fakeStore) CreateInviteCodes(_ context.Context, codes []accounts.InviteCode, actions []accounts.Action) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	for _, c := range codes {
		if _, ok := f.codes[c.Code]; ok {
			return accounts.ErrCodeTaken
		}
		f.codes[c.Code] = c
	}
	f.actions = append(f.actions, actions...)
	return nil
}

func (f *fakeStore) InviteCodes(context.Context, accounts.InviteCodeFilter, int, string) (accounts.Page[accounts.InviteCode], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var p accounts.Page[accounts.InviteCode]
	for _, c := range f.codes {
		p.Items = append(p.Items, c)
	}
	return p, f.fail
}

const (
	operator = "operator-sub"
	sam      = "sam-sub"
)

var now = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

func newService(signUp accounts.SignUp) (*accounts.Service, *fakeStore) {
	st := newFakeStore()
	return accounts.NewService(st, accounts.Options{SignUp: signUp, Operators: []string{operator}, Now: func() time.Time { return now }}), st
}

func TestJoinWithAnInviteCode(t *testing.T) {
	svc, st := newService(accounts.ByInvite)
	ctx := context.Background()

	code, err := makeCode(svc, accounts.Caller{ID: operator}, "  for Sam ", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-HJKMNP-TV-Z2-9]{12}$`).MatchString(code.Code) || code.Note != "for Sam" ||
		!code.ExpiresAt.Equal(now.AddDate(0, 0, accounts.DefaultInviteDays)) {
		t.Fatalf("code = %+v", code)
	}

	// Typed the way people type codes: lower case, with the dashes shown.
	typed := strings.ToLower(accounts.FormatCode(code.Code))
	a, ms, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: " Sam ", InviteCode: typed})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != sam || a.DisplayName != "Sam" || len(ms) != 1 || ms[0].Role != accounts.Owner || ms[0].OrganisationName != "Sam" {
		t.Fatalf("joined %+v %+v", a, ms)
	}
	if used := st.codes[code.Code]; used.UsedAt == nil || used.UsedBy != sam {
		t.Fatalf("code not used up: %+v", used)
	}

	// Sam's account and organisation can be found again.
	a, ms, err = svc.Me(ctx, sam)
	if err != nil || a.ID != sam || len(ms) != 1 {
		t.Fatalf("Me = %+v %+v %v", a, ms, err)
	}
	m, err := svc.Membership(ctx, sam, ms[0].OrganisationID)
	if err != nil || m.Role != accounts.Owner {
		t.Fatalf("Membership = %+v %v", m, err)
	}

	// The code works once.
	if _, _, err := svc.Join(ctx, "alex-sub", accounts.JoinInput{DisplayName: "Alex", InviteCode: code.Code}); !errors.Is(err, accounts.ErrInviteInvalid) {
		t.Fatalf("second use: %v", err)
	}
	// And Sam can't join twice.
	if _, _, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam", InviteCode: "x"}); !errors.Is(err, accounts.ErrAlreadyJoined) {
		t.Fatalf("joining twice: %v", err)
	}
}

func TestJoinRules(t *testing.T) {
	ctx := context.Background()

	svc, _ := newService(accounts.ByInvite)
	for _, code := range []string{"", " - "} {
		if _, _, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam", InviteCode: code}); !errors.Is(err, accounts.ErrInviteRequired) {
			t.Errorf("code %q: %v", code, err)
		}
	}
	if _, _, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam", InviteCode: "NOPE-NOPE-NOPE"}); !errors.Is(err, accounts.ErrInviteInvalid) {
		t.Errorf("unknown code: %v", err)
	}
	// Operators need no code.
	if _, ms, err := svc.Join(ctx, operator, accounts.JoinInput{DisplayName: "Op", OrganisationName: "Acme"}); err != nil || ms[0].OrganisationName != "Acme" {
		t.Errorf("operator: %+v %v", ms, err)
	}

	// Expired codes don't work.
	svc, st := newService(accounts.ByInvite)
	st.codes["EXPIREDCODE1"] = accounts.InviteCode{Code: "EXPIREDCODE1", CreatedAt: now.Add(-48 * time.Hour), ExpiresAt: now}
	if _, _, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam", InviteCode: "EXPIREDCODE1"}); !errors.Is(err, accounts.ErrInviteInvalid) {
		t.Errorf("expired code: %v", err)
	}

	// With open sign-up anyone can join.
	svc, _ = newService(accounts.Open)
	if _, _, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam"}); err != nil {
		t.Errorf("open: %v", err)
	}
}

func TestOnlyOperatorsHandleInviteCodes(t *testing.T) {
	svc, _ := newService(accounts.ByInvite)
	ctx := context.Background()
	if _, err := makeCode(svc, accounts.Caller{ID: sam}, "", 7); !errors.Is(err, accounts.ErrNotOperator) {
		t.Errorf("create: %v", err)
	}
	if _, err := svc.InviteCodes(ctx, accounts.Caller{ID: sam}, "", "", 10, ""); !errors.Is(err, accounts.ErrNotOperator) {
		t.Errorf("list: %v", err)
	}
	if svc.IsOperator("") {
		t.Error("nobody is an operator")
	}
	c, err := makeCode(svc, accounts.Caller{ID: operator}, "", 7)
	if err != nil || !c.ExpiresAt.Equal(now.AddDate(0, 0, 7)) {
		t.Fatalf("create = %+v %v", c, err)
	}
	p, err := svc.InviteCodes(ctx, accounts.Caller{ID: operator}, "", "", 10, "")
	if err != nil || len(p.Items) != 1 {
		t.Fatalf("list = %+v %v", p, err)
	}
}

func TestStoreErrors(t *testing.T) {
	svc, st := newService(accounts.Open)
	ctx := context.Background()
	st.fail = errors.New("database down")
	if _, _, err := svc.Me(ctx, sam); !errors.Is(err, st.fail) {
		t.Errorf("Me: %v", err)
	}
	if _, _, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam"}); !errors.Is(err, st.fail) {
		t.Errorf("Join: %v", err)
	}
	if _, err := makeCode(svc, accounts.Caller{ID: operator}, "", 1); !errors.Is(err, st.fail) {
		t.Errorf("CreateInviteCode: %v", err)
	}
	// Memberships failing after the account is found.
	st.fail = nil
	_, _, _ = svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam"})
	if _, err := svc.Membership(ctx, "alex-sub", uuid.New()); !errors.Is(err, accounts.ErrNotMember) {
		t.Errorf("Membership: %v", err)
	}
}

func TestCodes(t *testing.T) {
	if got := accounts.NormaliseCode(" kx7q-m2pd 9whf "); got != "KX7QM2PD9WHF" {
		t.Errorf("NormaliseCode = %q", got)
	}
	if got := accounts.FormatCode("KX7QM2PD9WHF"); got != "KX7Q-M2PD-9WHF" {
		t.Errorf("FormatCode = %q", got)
	}
	// Default sign-up is by invitation.
	svc := accounts.NewService(newFakeStore(), accounts.Options{})
	if _, _, err := svc.Join(context.Background(), sam, accounts.JoinInput{DisplayName: "Sam"}); !errors.Is(err, accounts.ErrInviteRequired) {
		t.Errorf("default sign-up: %v", err)
	}
}

func makeCode(svc *accounts.Service, by accounts.Caller, note string, days int) (accounts.InviteCode, error) {
	cs, err := svc.CreateInviteCodes(context.Background(), by, 1, note, days)
	if err != nil {
		return accounts.InviteCode{}, err
	}
	return cs[0], nil
}
