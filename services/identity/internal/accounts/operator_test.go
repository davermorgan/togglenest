package accounts_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

func (f *fakeStore) Actions(context.Context, int, string) (accounts.Page[accounts.RecordedAction], error) {
	var p accounts.Page[accounts.RecordedAction]
	for _, a := range f.actions {
		p.Items = append(p.Items, accounts.RecordedAction{Action: a})
	}
	return p, f.fail
}

// Finding things is the store's work: integration tests cover it.
func (f *fakeStore) FindAccounts(context.Context, string, int, string) (accounts.Page[accounts.Account], error) {
	return accounts.Page[accounts.Account]{}, f.fail
}

func (f *fakeStore) FindOrganisations(context.Context, string, int, string) (accounts.Page[accounts.Organisation], error) {
	return accounts.Page[accounts.Organisation]{}, f.fail
}

func (f *fakeStore) RevokeInviteCode(context.Context, string, accounts.Action) (accounts.InviteCode, error) {
	return accounts.InviteCode{}, f.fail
}

func (f *fakeStore) Joined(context.Context, string) (accounts.Joined, error) {
	return accounts.Joined{}, f.fail
}

func (f *fakeStore) CodeUsedBy(context.Context, string) (*accounts.InviteCode, error) {
	return nil, f.fail
}

func (f *fakeStore) Organisation(context.Context, uuid.UUID) (accounts.Organisation, error) {
	return accounts.Organisation{}, f.fail
}

func (f *fakeStore) MakeOwner(context.Context, uuid.UUID, string, accounts.Action) error {
	return f.fail
}

func TestCheckOperator(t *testing.T) {
	any := accounts.NewService(newFakeStore(), accounts.Options{Operators: []string{operator}})
	strong := accounts.NewService(newFakeStore(), accounts.Options{Operators: []string{operator}, OperatorACR: []string{"mfa", "passkey"}})
	for _, c := range []struct {
		svc  *accounts.Service
		by   accounts.Caller
		want error
	}{
		{any, accounts.Caller{ID: operator}, nil},
		{any, accounts.Caller{ID: sam, ACR: "mfa"}, accounts.ErrNotOperator},
		{any, accounts.Caller{}, accounts.ErrNotOperator},
		{strong, accounts.Caller{ID: operator, ACR: "passkey"}, nil},
		{strong, accounts.Caller{ID: operator, ACR: "password"}, accounts.ErrStepUp},
		{strong, accounts.Caller{ID: operator}, accounts.ErrStepUp},
		{strong, accounts.Caller{ID: sam}, accounts.ErrNotOperator},
	} {
		if err := c.svc.CheckOperator(c.by); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", c.by, err, c.want)
		}
	}
}

func TestOperatorsActionsAreRecorded(t *testing.T) {
	svc, _ := newService(accounts.ByInvite)
	ctx := context.Background()
	code, err := makeCode(svc, accounts.Caller{ID: operator}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.Actions(ctx, accounts.Caller{ID: operator}, 10, "")
	if err != nil || len(p.Items) != 1 {
		t.Fatalf("actions = %+v %v", p, err)
	}
	if a := p.Items[0]; a.OperatorID != operator || a.Name != accounts.InviteCodeCreated || a.Target.ID != accounts.FormatCode(code.Code) || !a.At.Equal(now) {
		t.Errorf("action = %+v", a)
	}
	if _, err := svc.Actions(ctx, accounts.Caller{ID: sam}, 10, ""); !errors.Is(err, accounts.ErrNotOperator) {
		t.Errorf("sam reads the record: %v", err)
	}
}

func (f *fakeStore) SuspendAccount(context.Context, string, *accounts.Suspension, accounts.Action) error {
	return f.fail
}

func (f *fakeStore) SuspendOrganisation(context.Context, uuid.UUID, *accounts.Suspension, accounts.Action) error {
	return f.fail
}

func (f *fakeStore) StartRemovingOrganisation(context.Context, uuid.UUID) error { return f.fail }

func (f *fakeStore) RemoveOrganisation(context.Context, uuid.UUID, accounts.Action) error {
	return f.fail
}

func (f *fakeStore) StartRemovingAccount(context.Context, string) ([]uuid.UUID, error) {
	return nil, f.fail
}

func (f *fakeStore) RemoveAccount(context.Context, string, accounts.Action) error { return f.fail }

func (f *fakeStore) CurrentNotices(context.Context, string, []uuid.UUID, time.Time) ([]accounts.Notice, error) {
	return nil, f.fail
}

func (f *fakeStore) DismissNotice(context.Context, string, uuid.UUID, time.Time) error {
	return f.fail
}

func (f *fakeStore) LatestNotices(context.Context) ([]accounts.Notice, error) { return nil, f.fail }

func (f *fakeStore) CreateNotice(context.Context, accounts.Notice, accounts.Action) error {
	return f.fail
}

func (f *fakeStore) ChangeNotice(context.Context, uuid.UUID, func(accounts.Notice) accounts.NoticeContent, accounts.Action) (accounts.Notice, error) {
	return accounts.Notice{}, f.fail
}

func (f *fakeStore) Ping(context.Context) error { return f.fail }
