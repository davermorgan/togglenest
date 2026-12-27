package flags_test

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// fakeStore is an in-memory flags.Store with the same rules as the MongoDB
// one, whose integration tests are in package httpapi. Paging isn't faked.
type fakeStore struct {
	saved      []flags.KeyCount
	countsFail error
	own        flags.Limits
	mu         sync.Mutex
	projects   map[uuid.UUID]flags.Project
	flags      map[string]flags.Flag // projectID/key
	keys       map[uuid.UUID]flags.SDKKey
	fail       error
}

func newFakeStore() *fakeStore {
	return &fakeStore{projects: map[uuid.UUID]flags.Project{}, flags: map[string]flags.Flag{}, keys: map[uuid.UUID]flags.SDKKey{}}
}

func fk(p uuid.UUID, key string) string { return p.String() + "/" + key }

func (f *fakeStore) CreateProject(_ context.Context, p flags.Project) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.projects[p.ID] = p
	return nil
}

func (f *fakeStore) Project(_ context.Context, id uuid.UUID) (flags.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return flags.Project{}, f.fail
	}
	p, ok := f.projects[id]
	if !ok {
		return flags.Project{}, flags.ErrNotFound
	}
	return p, nil
}

func (f *fakeStore) Projects(_ context.Context, org uuid.UUID, _ int, _ string) (flags.Page[flags.Project], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var p flags.Page[flags.Project]
	for _, pr := range f.projects {
		if pr.OrganisationID == org {
			p.Items = append(p.Items, pr)
		}
	}
	return p, f.fail
}

func (f *fakeStore) CreateFlag(_ context.Context, fl flags.Flag) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.flags[fk(fl.ProjectID, fl.Key)]; ok {
		return flags.ErrFlagExists
	}
	f.flags[fk(fl.ProjectID, fl.Key)] = fl
	return nil
}

func (f *fakeStore) Flag(_ context.Context, p uuid.UUID, key string) (flags.Flag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fl, ok := f.flags[fk(p, key)]
	if !ok {
		return flags.Flag{}, flags.ErrNotFound
	}
	return fl, nil
}

func (f *fakeStore) AllFlags(_ context.Context, p uuid.UUID) ([]flags.Flag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	var out []flags.Flag
	for _, fl := range f.flags {
		if fl.ProjectID == p {
			out = append(out, fl)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (f *fakeStore) Flags(ctx context.Context, p uuid.UUID, _ int, _ string) (flags.Page[flags.Flag], error) {
	all, err := f.AllFlags(ctx, p)
	return flags.Page[flags.Flag]{Items: all}, err
}

func (f *fakeStore) UpdateFlag(_ context.Context, fl flags.Flag, basedOn int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	old, ok := f.flags[fk(fl.ProjectID, fl.Key)]
	if !ok {
		return flags.ErrNotFound
	}
	if old.Version != basedOn {
		return flags.ErrVersionConflict
	}
	f.flags[fk(fl.ProjectID, fl.Key)] = fl
	return nil
}

func (f *fakeStore) DeleteFlag(_ context.Context, p uuid.UUID, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.flags[fk(p, key)]; !ok {
		return flags.ErrNotFound
	}
	delete(f.flags, fk(p, key))
	return nil
}

func (f *fakeStore) CreateSDKKey(_ context.Context, k flags.SDKKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys[k.ID] = k
	return nil
}

func (f *fakeStore) SDKKeys(_ context.Context, p uuid.UUID) ([]flags.SDKKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []flags.SDKKey
	for _, k := range f.keys {
		if k.ProjectID == p {
			out = append(out, k)
		}
	}
	return out, nil
}

func (f *fakeStore) SDKKeyByHash(_ context.Context, hash string) (flags.SDKKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range f.keys {
		if k.Hash == hash {
			return k, nil
		}
	}
	return flags.SDKKey{}, flags.ErrNotFound
}

func (f *fakeStore) DeleteSDKKey(_ context.Context, p, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k, ok := f.keys[id]; !ok || k.ProjectID != p {
		return flags.ErrNotFound
	}
	delete(f.keys, id)
	return nil
}

// members says the caller is in the organisations listed, and no others.
type members map[uuid.UUID]bool

// Operators are the handler's concern: httpapi's tests cover them.
func (m members) CheckOperator(context.Context) error { return nil }

func (m members) Membership(_ context.Context, org uuid.UUID) (flags.Membership, error) {
	if m[org] {
		return flags.Membership{Role: "owner"}, nil
	}
	return flags.Membership{}, flags.ErrNotMember
}

var (
	org      = uuid.MustParse("01940000-0000-7000-8000-000000000001")
	otherOrg = uuid.MustParse("01940000-0000-7000-8000-000000000002")
	now      = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
)

func setup(t *testing.T) (*flags.Service, *fakeStore, flags.Project) {
	t.Helper()
	st := newFakeStore()
	svc := flags.NewService(st, members{org: true}).WithClock(func() time.Time { return now })
	p, err := svc.CreateProject(context.Background(), org, " Web shop ")
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, p
}

func checkoutFlag() flags.NewFlag {
	return flags.NewFlag{Key: "new-checkout", Name: "New checkout", Type: flags.Boolean,
		Variants: map[string]any{"on": true, "off": false}, DefaultVariant: "on"}
}

func TestProjects(t *testing.T) {
	svc, _, p := setup(t)
	ctx := context.Background()
	if p.Name != "Web shop" || len(p.Environments) != 2 || p.Environments[1].Key != "production" || !p.CreatedAt.Equal(now) {
		t.Fatalf("project = %+v", p)
	}
	if page, err := svc.Projects(ctx, org, 10, ""); err != nil || len(page.Items) != 1 {
		t.Fatalf("projects = %+v %v", page, err)
	}
	if got, err := svc.Project(ctx, p.ID); err != nil || got.ID != p.ID {
		t.Fatalf("project = %+v %v", got, err)
	}
	// Another organisation's projects can't be listed or made, and its
	// projects look like they don't exist.
	if _, err := svc.Projects(ctx, otherOrg, 10, ""); !errors.Is(err, flags.ErrNotMember) {
		t.Errorf("list other org: %v", err)
	}
	if _, err := svc.CreateProject(ctx, otherOrg, "x"); !errors.Is(err, flags.ErrNotMember) {
		t.Errorf("create in other org: %v", err)
	}
	outsider := flags.NewService(newFakeStore(), members{})
	if _, err := outsider.Project(ctx, p.ID); !errors.Is(err, flags.ErrNotFound) {
		t.Errorf("unknown project: %v", err)
	}
}

func TestFlagLifecycle(t *testing.T) {
	svc, _, p := setup(t)
	ctx := context.Background()

	f, err := svc.CreateFlag(ctx, p.ID, checkoutFlag())
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || !reflect.DeepEqual(f.Environments["production"], flags.Setting{Enabled: false, Variant: "on"}) || len(f.Environments) != 2 {
		t.Fatalf("flag = %+v", f)
	}
	if _, err := svc.CreateFlag(ctx, p.ID, checkoutFlag()); !errors.Is(err, flags.ErrFlagExists) {
		t.Fatalf("duplicate: %v", err)
	}

	// Turn it on in production.
	envs := map[string]flags.Setting{"development": {Enabled: true, Variant: "on"}, "production": {Enabled: true, Variant: "off"}}
	f, err = svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{Name: "Checkout", Variants: f.Variants, Environments: envs, Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != 2 || !f.Environments["production"].Enabled || f.Name != "Checkout" {
		t.Fatalf("updated = %+v", f)
	}
	// A change from version 1 again is a conflict.
	if _, err := svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{Variants: f.Variants, Environments: envs, Version: 1}); !errors.Is(err, flags.ErrVersionConflict) {
		t.Fatalf("stale update: %v", err)
	}
	if got, err := svc.Flag(ctx, p.ID, f.Key); err != nil || got.Version != 2 {
		t.Fatalf("get = %+v %v", got, err)
	}
	if page, err := svc.Flags(ctx, p.ID, 10, ""); err != nil || len(page.Items) != 1 {
		t.Fatalf("list = %+v %v", page, err)
	}
	if err := svc.DeleteFlag(ctx, p.ID, f.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Flag(ctx, p.ID, f.Key); !errors.Is(err, flags.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{Version: 2}); !errors.Is(err, flags.ErrNotFound) {
		t.Fatalf("update deleted: %v", err)
	}
}

func TestFlagValidation(t *testing.T) {
	svc, _, p := setup(t)
	ctx := context.Background()

	fields := func(err error) string {
		var ve *flags.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("not a validation error: %v", err)
		}
		var out []string
		for _, f := range ve.Fields {
			out = append(out, f.Field)
		}
		return strings.Join(out, ",")
	}

	for _, c := range []struct {
		name string
		in   flags.NewFlag
		want string
	}{
		{"bad default", flags.NewFlag{Key: "a", Type: flags.String, Variants: map[string]any{"x": "1"}, DefaultVariant: "y"}, "defaultVariant"},
		{"wrong types", flags.NewFlag{Key: "a", Type: flags.Boolean, Variants: map[string]any{"on": "yes", "off": false}, DefaultVariant: "off"}, "variants.on"},
		{"bad name", flags.NewFlag{Key: "a", Type: flags.String, Variants: map[string]any{"no spaces": "x", "ok": "y"}, DefaultVariant: "ok"}, "variants.no spaces"},
		{"not whole", flags.NewFlag{Key: "a", Type: flags.Integer, Variants: map[string]any{"a": 1.5, "b": 2.0}, DefaultVariant: "b"}, "variants.a"},
		{"too big", flags.NewFlag{Key: "a", Type: flags.Integer, Variants: map[string]any{"a": 1e300}, DefaultVariant: "a"}, "variants.a"},
		{"not an object", flags.NewFlag{Key: "a", Type: flags.Object, Variants: map[string]any{"a": "x"}, DefaultVariant: "a"}, "variants.a"},
		{"not a number", flags.NewFlag{Key: "a", Type: flags.Float, Variants: map[string]any{"a": "1"}, DefaultVariant: "a"}, "variants.a"},
		{"unknown type", flags.NewFlag{Key: "a", Type: "date", Variants: map[string]any{"a": "1"}, DefaultVariant: "a"}, "variants.a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := svc.CreateFlag(ctx, p.ID, c.in)
			if got := fields(err); got != c.want {
				t.Fatalf("fields = %s, want %s (%v)", got, c.want, err)
			}
			if err.Error() == "" {
				t.Fatal("no message")
			}
		})
	}

	// Every type's values that are allowed.
	for _, in := range []flags.NewFlag{
		{Key: "s", Type: flags.String, Variants: map[string]any{"a": "x"}, DefaultVariant: "a"},
		{Key: "i", Type: flags.Integer, Variants: map[string]any{"a": 3.0}, DefaultVariant: "a"},
		{Key: "f", Type: flags.Float, Variants: map[string]any{"a": 0.5}, DefaultVariant: "a"},
		{Key: "o", Type: flags.Object, Variants: map[string]any{"a": map[string]any{"x": 1.0}, "b": []any{1.0}}, DefaultVariant: "a"},
	} {
		if _, err := svc.CreateFlag(ctx, p.ID, in); err != nil {
			t.Errorf("%s: %v", in.Type, err)
		}
	}

	f, _ := svc.CreateFlag(ctx, p.ID, checkoutFlag())
	_, err := svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{
		Variants:     f.Variants,
		Environments: map[string]flags.Setting{"development": {Variant: "maybe"}, "staging": {Variant: "on"}},
		Version:      1,
	})
	if got := fields(err); got != "environments.development.variant,environments.production,environments.staging" {
		t.Fatalf("fields = %s", got)
	}
	if (&flags.ValidationError{}).Error() != "invalid" {
		t.Error("empty validation error message")
	}
}

func TestEvaluate(t *testing.T) {
	svc, _, p := setup(t)
	ctx := context.Background()

	key, secret, err := svc.CreateSDKKey(ctx, p.ID, "production", " Web app ")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(secret, flags.SecretPrefix) || !strings.HasPrefix(secret, key.Hint) || len(key.Hint) != 9 ||
		key.Hash == secret || key.Name != "Web app" {
		t.Fatalf("key = %+v, secret %q", key, secret)
	}
	got, err := svc.Authenticate(ctx, secret)
	if err != nil || got.ID != key.ID {
		t.Fatalf("authenticate = %+v %v", got, err)
	}
	for _, bad := range []string{"", "nope", flags.SecretPrefix + "0000"} {
		if _, err := svc.Authenticate(ctx, bad); !errors.Is(err, flags.ErrUnknownKey) {
			t.Errorf("authenticate %q: %v", bad, err)
		}
	}

	f, _ := svc.CreateFlag(ctx, p.ID, checkoutFlag())
	_, _ = svc.CreateFlag(ctx, p.ID, flags.NewFlag{Key: "banner", Type: flags.String, Variants: map[string]any{"a": "Hello"}, DefaultVariant: "a"})

	// Off: no value, so the SDK uses its default.
	ev, err := svc.Evaluate(ctx, key, f.Key, nil)
	if err != nil || ev.Reason != flags.Disabled || ev.HasValue {
		t.Fatalf("off = %+v %v", ev, err)
	}
	_, tagOff, _ := svc.EvaluateAll(ctx, key, nil)

	// On in production, serving "off": false.
	_, err = svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{Variants: f.Variants, Version: 1, Environments: map[string]flags.Setting{
		"development": {Enabled: false, Variant: "on"}, "production": {Enabled: true, Variant: "off"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	ev, err = svc.Evaluate(ctx, key, f.Key, nil)
	if err != nil || ev.Reason != flags.Static || ev.Variant != "off" || ev.Value != false || !ev.HasValue {
		t.Fatalf("on = %+v %v", ev, err)
	}
	all, tagOn, err := svc.EvaluateAll(ctx, key, nil)
	if err != nil || len(all) != 2 || all[0].Key != "banner" || all[1].Key != "new-checkout" || tagOn == tagOff || !strings.HasPrefix(tagOn, `"`) {
		t.Fatalf("all = %+v %s %v", all, tagOn, err)
	}
	if _, again, _ := svc.EvaluateAll(ctx, key, nil); again != tagOn {
		t.Fatal("ETag changed without a change")
	}
	if _, err := svc.Evaluate(ctx, key, "nothing", nil); !errors.Is(err, flags.ErrNotFound) {
		t.Fatalf("unknown flag: %v", err)
	}

	// Keys are listed and revoked.
	if keys, err := svc.SDKKeys(ctx, p.ID); err != nil || len(keys) != 1 {
		t.Fatalf("keys = %+v %v", keys, err)
	}
	if err := svc.RevokeSDKKey(ctx, p.ID, key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, secret); !errors.Is(err, flags.ErrUnknownKey) {
		t.Fatalf("revoked key: %v", err)
	}
	if _, _, err := svc.CreateSDKKey(ctx, p.ID, "staging", "x"); err == nil {
		t.Fatal("key for an unknown environment")
	}
}

func TestStoreErrors(t *testing.T) {
	svc, st, p := setup(t)
	ctx := context.Background()
	st.fail = errors.New("database down")
	if _, err := svc.Project(ctx, p.ID); !errors.Is(err, st.fail) {
		t.Errorf("Project: %v", err)
	}
	if _, err := svc.CreateProject(ctx, org, "x"); !errors.Is(err, st.fail) {
		t.Errorf("CreateProject: %v", err)
	}
	if _, _, err := svc.EvaluateAll(ctx, flags.SDKKey{ProjectID: p.ID}, nil); !errors.Is(err, st.fail) {
		t.Errorf("EvaluateAll: %v", err)
	}
	for name, err := range map[string]error{
		"CreateFlag":   func() error { _, err := svc.CreateFlag(ctx, p.ID, checkoutFlag()); return err }(),
		"Flag":         func() error { _, err := svc.Flag(ctx, p.ID, "x"); return err }(),
		"Flags":        func() error { _, err := svc.Flags(ctx, p.ID, 1, ""); return err }(),
		"UpdateFlag":   func() error { _, err := svc.UpdateFlag(ctx, p.ID, "x", flags.FlagChange{}); return err }(),
		"DeleteFlag":   svc.DeleteFlag(ctx, p.ID, "x"),
		"CreateSDKKey": func() error { _, _, err := svc.CreateSDKKey(ctx, p.ID, "production", "x"); return err }(),
		"SDKKeys":      func() error { _, err := svc.SDKKeys(ctx, p.ID); return err }(),
		"RevokeSDKKey": svc.RevokeSDKKey(ctx, p.ID, uuid.New()),
	} {
		if !errors.Is(err, st.fail) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Membership errors other than "not a member" aren't hidden.
type brokenMembers struct{ members }

func (brokenMembers) Membership(context.Context, uuid.UUID) (flags.Membership, error) {
	return flags.Membership{}, errors.New("identity unavailable")
}

func TestMembersUnavailable(t *testing.T) {
	_, st, p := setup(t)
	svc := flags.NewService(st, brokenMembers{})
	if _, err := svc.Project(context.Background(), p.ID); err == nil || errors.Is(err, flags.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestSalt(t *testing.T) {
	svc, st, p := setup(t)
	ctx := context.Background()
	f, err := svc.CreateFlag(ctx, p.ID, checkoutFlag())
	if err != nil || f.Salt == "" {
		t.Fatalf("new flag's salt: %q %v", f.Salt, err)
	}
	// A flag made before salts gets one when it's saved, and keeps it.
	old := st.flags[fk(p.ID, f.Key)]
	old.Salt = ""
	st.flags[fk(p.ID, f.Key)] = old
	saved, err := svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{Variants: f.Variants, Environments: f.Environments, Version: f.Version})
	if err != nil || saved.Salt == "" {
		t.Fatalf("saved salt: %q %v", saved.Salt, err)
	}
	again, err := svc.UpdateFlag(ctx, p.ID, f.Key, flags.FlagChange{Variants: f.Variants, Environments: f.Environments, Version: saved.Version})
	if err != nil || again.Salt != saved.Salt {
		t.Fatalf("salt changed: %q %q %v", saved.Salt, again.Salt, err)
	}
}

func (f *fakeStore) Usage(context.Context, []uuid.UUID) (flags.Usage, error) {
	return flags.Usage{}, nil
}

func (f *fakeStore) FindSDKKey(context.Context, string) (flags.SDKKey, error) {
	return flags.SDKKey{}, flags.ErrNotFound
}

func (f *fakeStore) SDKKey(context.Context, uuid.UUID) (flags.SDKKey, error) {
	return flags.SDKKey{}, flags.ErrNotFound
}

func (f *fakeStore) RevokeSDKKey(context.Context, uuid.UUID, flags.Action) (flags.SDKKey, error) {
	return flags.SDKKey{}, flags.ErrNotFound
}

func (f *fakeStore) Actions(context.Context, int, string) (flags.Page[flags.Action], error) {
	return flags.Page[flags.Action]{}, nil
}

func (f *fakeStore) RemoveOrganisation(context.Context, uuid.UUID, flags.Action) (bool, error) {
	return false, nil
}

func (f *fakeStore) AddCounts(_ context.Context, counts []flags.KeyCount) error {
	if f.countsFail != nil {
		return f.countsFail
	}
	f.saved = append(f.saved, counts...)
	return nil
}

func (f *fakeStore) EvaluationCounts(context.Context, bool, time.Time, int) ([]flags.EvaluationCount, error) {
	return nil, nil
}

func (f *fakeStore) Limits(context.Context, uuid.UUID) (flags.Limits, error) { return f.own, nil }

func (f *fakeStore) ProjectLimits(context.Context, uuid.UUID) (flags.Limits, error) {
	return f.own, f.countsFail
}

func (f *fakeStore) SetLimits(context.Context, uuid.UUID, flags.Limits, flags.Action) error {
	return nil
}

func (f *fakeStore) CountProjects(context.Context, uuid.UUID) (int, error) {
	return len(f.projects), nil
}
func (f *fakeStore) CountFlags(context.Context, uuid.UUID) (int, error)   { return len(f.flags), nil }
func (f *fakeStore) CountSDKKeys(context.Context, uuid.UUID) (int, error) { return len(f.keys), nil }

func (f *fakeStore) Ping(context.Context) error { return nil }
