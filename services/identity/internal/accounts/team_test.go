package accounts_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// The fake store's half of ADR 0028. Counting owners, members and invites is
// the real store's job, tested in package httpapi.

func (f *fakeStore) accept(accountID, code string, at time.Time) (accounts.Membership, error) {
	i := slices.IndexFunc(f.invites, func(i accounts.TeamInvite) bool { return i.Code == code && at.Before(i.ExpiresAt) })
	if i < 0 {
		return accounts.Membership{}, accounts.ErrInviteInvalid
	}
	inv := f.invites[i]
	f.invites = slices.Delete(f.invites, i, i+1)
	m := accounts.Membership{ID: uuid.NewString(), OrganisationID: inv.OrganisationID, AccountID: accountID, Role: inv.Role, CreatedAt: at}
	f.members = append(f.members, m)
	return m, nil
}

func (f *fakeStore) AcceptTeamInvite(_ context.Context, accountID, code string, at time.Time, _ int) (accounts.Membership, error) {
	return f.accept(accountID, code, at)
}

func (f *fakeStore) Members(_ context.Context, org uuid.UUID) ([]accounts.OrganisationMember, error) {
	var out []accounts.OrganisationMember
	for _, m := range f.members {
		if m.OrganisationID == org {
			out = append(out, accounts.OrganisationMember{Membership: m, DisplayName: f.accounts[m.AccountID].DisplayName})
		}
	}
	return out, f.fail
}

func (f *fakeStore) find(org uuid.UUID, id string) int {
	return slices.IndexFunc(f.members, func(m accounts.Membership) bool { return m.OrganisationID == org && m.ID == id })
}

func (f *fakeStore) ChangeRole(_ context.Context, org uuid.UUID, id string, role accounts.Role) (accounts.OrganisationMember, error) {
	i := f.find(org, id)
	if i < 0 {
		return accounts.OrganisationMember{}, accounts.ErrNotMember
	}
	f.members[i].Role = role
	return accounts.OrganisationMember{Membership: f.members[i]}, nil
}

func (f *fakeStore) RemoveMember(_ context.Context, org uuid.UUID, id string) error {
	i := f.find(org, id)
	if i < 0 {
		return accounts.ErrNotMember
	}
	f.members = slices.Delete(f.members, i, i+1)
	return nil
}

func (f *fakeStore) CreateTeamInvite(_ context.Context, i accounts.TeamInvite, _ int) error {
	if f.fail != nil {
		return f.fail
	}
	f.invites = append(f.invites, i)
	return nil
}

func (f *fakeStore) TeamInvites(context.Context, uuid.UUID, time.Time) ([]accounts.TeamInvite, error) {
	return f.invites, f.fail
}

func (f *fakeStore) DeleteTeamInvite(_ context.Context, _, id uuid.UUID) error {
	i := slices.IndexFunc(f.invites, func(i accounts.TeamInvite) bool { return i.ID == id })
	if i < 0 {
		return accounts.ErrNoTeamInvite
	}
	f.invites = slices.Delete(f.invites, i, i+1)
	return nil
}

const alex = "alex-sub"

// team returns a service where the operator owns an organisation.
func team(t *testing.T) (*accounts.Service, *fakeStore, uuid.UUID) {
	t.Helper()
	svc, st := newService(accounts.ByInvite)
	_, ms, err := svc.Join(context.Background(), operator, accounts.JoinInput{DisplayName: "Op", OrganisationName: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, ms[0].OrganisationID
}

func TestJoinWithATeamInvite(t *testing.T) {
	svc, st, org := team(t)
	ctx := context.Background()
	inv, err := svc.CreateTeamInvite(ctx, operator, org, accounts.TeamInviteInput{Role: accounts.Member, Note: " Sam "})
	if err != nil || inv.Note != "Sam" || !inv.ExpiresAt.Equal(now.AddDate(0, 0, accounts.DefaultTeamInviteDays)) {
		t.Fatalf("invite = %+v %v", inv, err)
	}

	// It's Sam's invitation to Togglenest too, and the team comes first.
	_, ms, err := svc.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam", InviteCode: strings.ToLower(accounts.FormatCode(inv.Code))})
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 || ms[0].OrganisationID != org || ms[0].Role != accounts.Member || ms[1].Role != accounts.Owner || !ms[0].CreatedAt.Before(ms[1].CreatedAt) {
		t.Fatalf("memberships = %+v", ms)
	}
	if len(st.invites) != 0 {
		t.Error("the invite wasn't used up")
	}

	// A code that doesn't work is refused even where none is needed.
	open, _ := newService(accounts.Open)
	if _, _, err := open.Join(ctx, sam, accounts.JoinInput{DisplayName: "Sam", InviteCode: "EXPIRED"}); !errors.Is(err, accounts.ErrInviteInvalid) {
		t.Errorf("bad code with open sign-up: %v", err)
	}
}

func TestAcceptATeamInvite(t *testing.T) {
	svc, st, org := team(t)
	ctx := context.Background()
	inv, err := svc.CreateTeamInvite(ctx, operator, org, accounts.TeamInviteInput{Role: accounts.Owner, ExpiresInDays: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AcceptTeamInvite(ctx, sam, inv.Code); !errors.Is(err, accounts.ErrNotJoined) {
		t.Errorf("before joining: %v", err)
	}
	st.accounts[sam] = accounts.Account{ID: sam, DisplayName: "Sam"}
	if _, err := svc.AcceptTeamInvite(ctx, sam, " - "); !errors.Is(err, accounts.ErrInviteInvalid) {
		t.Errorf("no code: %v", err)
	}
	m, err := svc.AcceptTeamInvite(ctx, sam, accounts.FormatCode(inv.Code))
	if err != nil || m.OrganisationID != org || m.Role != accounts.Owner {
		t.Fatalf("accept = %+v %v", m, err)
	}
}

func TestWhoCanDoWhatInAnOrganisation(t *testing.T) {
	svc, st, org := team(t)
	ctx := context.Background()
	ownerID := st.members[0].ID
	st.members = append(st.members, accounts.Membership{ID: "m-sam", OrganisationID: org, AccountID: sam, Role: accounts.Member})

	for who, want := range map[string]error{sam: accounts.ErrNotOwner, alex: accounts.ErrNotMember} {
		if _, err := svc.CreateTeamInvite(ctx, who, org, accounts.TeamInviteInput{Role: accounts.Member}); !errors.Is(err, want) {
			t.Errorf("%s invites: %v", who, err)
		}
		if _, err := svc.TeamInvites(ctx, who, org); !errors.Is(err, want) {
			t.Errorf("%s lists invites: %v", who, err)
		}
		if err := svc.WithdrawTeamInvite(ctx, who, org, uuid.New()); !errors.Is(err, want) {
			t.Errorf("%s withdraws: %v", who, err)
		}
		if _, err := svc.ChangeRole(ctx, who, org, "m-sam", accounts.Owner); !errors.Is(err, want) {
			t.Errorf("%s changes a role: %v", who, err)
		}
		if _, err := svc.RemoveMember(ctx, who, org, ownerID); !errors.Is(err, want) {
			t.Errorf("%s removes the owner: %v", who, err)
		}
	}
	if _, err := svc.Members(ctx, alex, org); !errors.Is(err, accounts.ErrNotMember) {
		t.Errorf("a stranger lists members: %v", err)
	}
	if ms, err := svc.Members(ctx, sam, org); err != nil || len(ms) != 2 {
		t.Errorf("a member lists members: %+v %v", ms, err)
	}

	// Members can leave; owners can remove others.
	if left, err := svc.RemoveMember(ctx, sam, org, "m-sam"); err != nil || !left {
		t.Errorf("leave = %v %v", left, err)
	}
	st.members = append(st.members, accounts.Membership{ID: "m-alex", OrganisationID: org, AccountID: alex, Role: accounts.Member})
	if m, err := svc.ChangeRole(ctx, operator, org, "m-alex", accounts.Owner); err != nil || m.Role != accounts.Owner {
		t.Errorf("change role = %+v %v", m, err)
	}
	if left, err := svc.RemoveMember(ctx, operator, org, "m-alex"); err != nil || left {
		t.Errorf("remove = %v %v", left, err)
	}

	inv, err := svc.CreateTeamInvite(ctx, operator, org, accounts.TeamInviteInput{Role: accounts.Member})
	if err != nil {
		t.Fatal(err)
	}
	if is, err := svc.TeamInvites(ctx, operator, org); err != nil || len(is) != 1 {
		t.Errorf("invites = %+v %v", is, err)
	}
	if err := svc.WithdrawTeamInvite(ctx, operator, org, inv.ID); err != nil {
		t.Errorf("withdraw: %v", err)
	}
	st.fail = errors.New("database down")
	if _, err := svc.CreateTeamInvite(ctx, operator, org, accounts.TeamInviteInput{Role: accounts.Member}); !errors.Is(err, st.fail) {
		t.Errorf("store error: %v", err)
	}
}
