package flags

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/davermorgan/togglenest/libs/go/about"
)

// Service applies the rules on top of a Store, letting only members of a
// project's organisation near it.
type Service struct {
	store   Store
	members Members
	now     func() time.Time
	counter counter
	limits  Limits
	limiter limiter
	about   about.Service
}

func NewService(store Store, members Members) *Service {
	return &Service{store: store, members: members, now: time.Now}
}

// WithClock is for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// member checks the caller is in the organisation, returning ErrNotMember
// if not.
func (s *Service) member(ctx context.Context, organisationID uuid.UUID) error {
	_, err := s.members.Membership(ctx, organisationID)
	return err
}

// memberToChange is member, for changing what the organisation has:
// ErrOrganisationSuspended if nobody may.
func (s *Service) memberToChange(ctx context.Context, organisationID uuid.UUID) error {
	m, err := s.members.Membership(ctx, organisationID)
	if err == nil && m.Suspended {
		return ErrOrganisationSuspended
	}
	return err
}

// project returns the project if the caller is in its organisation. A
// project they can't see is ErrNotFound, as if it didn't exist.
func (s *Service) project(ctx context.Context, id uuid.UUID) (Project, error) {
	return s.projectFor(ctx, id, s.member)
}

// projectToChange is project, for changing it or what's in it.
func (s *Service) projectToChange(ctx context.Context, id uuid.UUID) (Project, error) {
	return s.projectFor(ctx, id, s.memberToChange)
}

func (s *Service) projectFor(ctx context.Context, id uuid.UUID, member func(context.Context, uuid.UUID) error) (Project, error) {
	p, err := s.store.Project(ctx, id)
	if err != nil {
		return Project{}, err
	}
	if err := member(ctx, p.OrganisationID); errors.Is(err, ErrNotMember) {
		return Project{}, ErrNotFound
	} else if err != nil {
		return Project{}, err
	}
	return p, nil
}

// CreateProject makes a project with the default environments.
func (s *Service) CreateProject(ctx context.Context, organisationID uuid.UUID, name string) (Project, error) {
	if err := s.memberToChange(ctx, organisationID); err != nil {
		return Project{}, err
	}
	if err := s.checkLimit(ctx, organisationID, func(l Limits) int { return l.Projects }, "projects", "An organisation",
		func() (int, error) { return s.store.CountProjects(ctx, organisationID) }); err != nil {
		return Project{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Project{}, err
	}
	p := Project{
		ID: id, OrganisationID: organisationID, Name: strings.TrimSpace(name),
		Environments: append([]Environment(nil), DefaultEnvironments...), CreatedAt: s.now().UTC(),
	}
	return p, s.store.CreateProject(ctx, p)
}

// Projects lists an organisation's projects.
func (s *Service) Projects(ctx context.Context, organisationID uuid.UUID, limit int, cursor string) (Page[Project], error) {
	if err := s.member(ctx, organisationID); err != nil {
		return Page[Project]{}, err
	}
	return s.store.Projects(ctx, organisationID, limit, cursor)
}

// Project returns a project.
func (s *Service) Project(ctx context.Context, id uuid.UUID) (Project, error) {
	return s.project(ctx, id)
}

// NewFlag is what making a flag takes.
type NewFlag struct {
	Key, Name, Description string
	Type                   Type
	Variants               map[string]any
	DefaultVariant         string
}

var variantName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,40}$`)

// CreateFlag makes a flag, off in every environment, serving DefaultVariant
// once turned on.
func (s *Service) CreateFlag(ctx context.Context, projectID uuid.UUID, in NewFlag) (Flag, error) {
	p, err := s.projectToChange(ctx, projectID)
	if err != nil {
		return Flag{}, err
	}
	ve := &ValidationError{}
	checkVariants(ve, in.Type, in.Variants)
	if _, ok := in.Variants[in.DefaultVariant]; !ok {
		ve.add("defaultVariant", "isn't one of the variants")
	}
	if err := ve.orNil(); err != nil {
		return Flag{}, err
	}
	if err := s.checkLimit(ctx, p.OrganisationID, func(l Limits) int { return l.Flags }, "flags", "A project",
		func() (int, error) { return s.store.CountFlags(ctx, projectID) }); err != nil {
		return Flag{}, err
	}
	now := s.now().UTC()
	f := Flag{
		ProjectID: projectID, Key: in.Key, Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description),
		Type: in.Type, Variants: in.Variants, Environments: map[string]Setting{}, Salt: newSalt(),
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	for _, e := range p.Environments {
		f.Environments[e.Key] = Setting{Enabled: false, Variant: in.DefaultVariant}
	}
	return f, s.store.CreateFlag(ctx, f)
}

// Flag returns one of a project's flags.
func (s *Service) Flag(ctx context.Context, projectID uuid.UUID, key string) (Flag, error) {
	if _, err := s.project(ctx, projectID); err != nil {
		return Flag{}, err
	}
	return s.store.Flag(ctx, projectID, key)
}

// Flags lists a project's flags.
func (s *Service) Flags(ctx context.Context, projectID uuid.UUID, limit int, cursor string) (Page[Flag], error) {
	if _, err := s.project(ctx, projectID); err != nil {
		return Page[Flag]{}, err
	}
	return s.store.Flags(ctx, projectID, limit, cursor)
}

// FlagChange is a whole flag as it should be, from Version.
type FlagChange struct {
	Name, Description string
	Variants          map[string]any
	Environments      map[string]Setting
	Version           int
}

// UpdateFlag saves a change to a flag, if nobody else has changed it since
// the version the change started from.
func (s *Service) UpdateFlag(ctx context.Context, projectID uuid.UUID, key string, in FlagChange) (Flag, error) {
	p, err := s.projectToChange(ctx, projectID)
	if err != nil {
		return Flag{}, err
	}
	f, err := s.store.Flag(ctx, projectID, key)
	if err != nil {
		return Flag{}, err
	}
	if f.Version != in.Version {
		return Flag{}, ErrVersionConflict
	}
	ve := &ValidationError{}
	checkVariants(ve, f.Type, in.Variants)
	for _, e := range p.Environments {
		set, ok := in.Environments[e.Key]
		if !ok {
			ve.add("environments."+e.Key, "is missing")
			continue
		}
		checkSetting(ve, "environments."+e.Key, in.Variants, set)
	}
	for _, k := range sortedKeys(in.Environments) {
		if !p.HasEnvironment(k) {
			ve.add("environments."+k, "isn't one of the project's environments")
		}
	}
	if err := ve.orNil(); err != nil {
		return Flag{}, err
	}
	f.Name, f.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	f.Variants, f.Environments = in.Variants, in.Environments
	if f.Salt == "" {
		f.Salt = newSalt()
	}
	f.Version++
	f.UpdatedAt = s.now().UTC()
	return f, s.store.UpdateFlag(ctx, f, in.Version)
}

// DeleteFlag deletes a flag. SDKs then get FLAG_NOT_FOUND.
func (s *Service) DeleteFlag(ctx context.Context, projectID uuid.UUID, key string) error {
	if _, err := s.projectToChange(ctx, projectID); err != nil {
		return err
	}
	return s.store.DeleteFlag(ctx, projectID, key)
}

// newSalt is a flag's random salt for rollouts.
func newSalt() string {
	return rand.Text()
}

// checkSetting checks an environment's setting against ADR 0027: what it
// serves names the flag's variants, rollouts add up, and conditions fit
// their operators.
func checkSetting(ve *ValidationError, field string, variants map[string]any, set Setting) {
	if _, ok := variants[set.Variant]; !ok {
		ve.add(field+".variant", "isn't one of the variants")
	}
	if set.Rollout != nil {
		checkRollout(ve, field+".rollout", variants, set.Rollout)
	}
	if len(set.Rules) > MaxRules {
		ve.add(field+".rules", fmt.Sprintf("can't have more than %d rules", MaxRules))
	}
	for i, r := range set.Rules {
		rf := fmt.Sprintf("%s.rules.%d", field, i)
		if len(r.Conditions) == 0 || len(r.Conditions) > MaxConditions {
			ve.add(rf+".conditions", fmt.Sprintf("needs 1 to %d conditions", MaxConditions))
		}
		for j, c := range r.Conditions {
			checkCondition(ve, fmt.Sprintf("%s.conditions.%d", rf, j), c)
		}
		switch {
		case r.Serve.Rollout != nil && r.Serve.Variant != "":
			ve.add(rf+".serve", "needs a variant or a rollout, not both")
		case r.Serve.Rollout != nil:
			checkRollout(ve, rf+".serve.rollout", variants, r.Serve.Rollout)
		default:
			if _, ok := variants[r.Serve.Variant]; !ok {
				ve.add(rf+".serve.variant", "isn't one of the variants")
			}
		}
	}
}

func checkRollout(ve *ValidationError, field string, variants map[string]any, rollout []Share) {
	if len(rollout) == 0 {
		ve.add(field, "needs at least one variant")
		return
	}
	total := 0
	seen := map[string]bool{}
	for i, sh := range rollout {
		if _, ok := variants[sh.Variant]; !ok {
			ve.add(fmt.Sprintf("%s.%d.variant", field, i), "isn't one of the variants")
		}
		if seen[sh.Variant] {
			ve.add(fmt.Sprintf("%s.%d.variant", field, i), "is in the rollout already")
		}
		seen[sh.Variant] = true
		if sh.Weight < 0 || sh.Weight > Buckets {
			ve.add(fmt.Sprintf("%s.%d.weight", field, i), fmt.Sprintf("must be 0 to %d", Buckets))
		}
		total += sh.Weight
	}
	if total != Buckets {
		ve.add(field, fmt.Sprintf("weights must add up to %d (100%%), not %d", Buckets, total))
	}
}

func checkCondition(ve *ValidationError, field string, c Condition) {
	if c.Attribute == "" {
		ve.add(field+".attribute", "is missing")
	}
	if len(c.Values) == 0 || len(c.Values) > MaxValues {
		ve.add(field+".values", fmt.Sprintf("needs 1 to %d values", MaxValues))
		return
	}
	var ok func(any) bool
	var want string
	switch c.Operator {
	case In, NotIn:
		ok, want = scalar, "strings, numbers or booleans"
	case StartsWith, EndsWith, Contains:
		ok, want = func(v any) bool { _, is := v.(string); return is }, "strings"
	case LessThan, LessThanOrEqual, GreaterThan, GreaterThanOrEqual:
		if len(c.Values) != 1 {
			ve.add(field+".values", "needs one number")
			return
		}
		ok, want = func(v any) bool { _, is := v.(float64); return is }, "a number"
	default:
		ve.add(field+".operator", "isn't an operator")
		return
	}
	for _, v := range c.Values {
		if !ok(v) {
			ve.add(field+".values", "must be "+want)
			return
		}
	}
}

func checkVariants(ve *ValidationError, t Type, variants map[string]any) {
	for _, name := range sortedKeys(variants) {
		field := "variants." + name
		if !variantName.MatchString(name) {
			ve.add(field, "needs a name of 1 to 40 letters, digits, '.', '_' or '-'")
			continue
		}
		if !ofType(t, variants[name]) {
			ve.add(field, fmt.Sprintf("isn't a %s", t))
		}
	}
}

// maxSafeInteger is the largest integer a JSON number carries exactly.
const maxSafeInteger = 1 << 53

func ofType(t Type, v any) bool {
	switch t {
	case Boolean:
		_, ok := v.(bool)
		return ok
	case String:
		_, ok := v.(string)
		return ok
	case Integer:
		n, ok := v.(float64)
		return ok && n == math.Trunc(n) && math.Abs(n) <= maxSafeInteger
	case Float:
		_, ok := v.(float64)
		return ok
	case Object:
		switch v.(type) {
		case map[string]any, []any:
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// SecretPrefix starts every SDK key's secret, so they're easy to spot, for
// example by secret scanners.
const SecretPrefix = "tn_"

// hintLength is how much of a secret is kept to tell keys apart: the prefix
// and 6 more characters, far too few to guess the rest from.
const hintLength = len(SecretPrefix) + 6

// CreateSDKKey makes a key for one of the project's environments. The secret
// is returned only now.
func (s *Service) CreateSDKKey(ctx context.Context, projectID uuid.UUID, environment, name string) (SDKKey, string, error) {
	p, err := s.projectToChange(ctx, projectID)
	if err != nil {
		return SDKKey{}, "", err
	}
	if !p.HasEnvironment(environment) {
		return SDKKey{}, "", &ValidationError{Fields: []FieldError{{Field: "environment", Message: "isn't one of the project's environments"}}}
	}
	if err := s.checkLimit(ctx, p.OrganisationID, func(l Limits) int { return l.SDKKeys }, "SDK keys", "A project",
		func() (int, error) { return s.store.CountSDKKeys(ctx, projectID) }); err != nil {
		return SDKKey{}, "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return SDKKey{}, "", err
	}
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	secret := SecretPrefix + hex.EncodeToString(raw)
	k := SDKKey{
		ID: id, ProjectID: projectID, Environment: environment, Name: strings.TrimSpace(name),
		Hint: secret[:hintLength], Hash: HashSecret(secret), CreatedAt: s.now().UTC(),
	}
	return k, secret, s.store.CreateSDKKey(ctx, k)
}

// SDKKeys lists a project's keys.
func (s *Service) SDKKeys(ctx context.Context, projectID uuid.UUID) ([]SDKKey, error) {
	if _, err := s.project(ctx, projectID); err != nil {
		return nil, err
	}
	return s.store.SDKKeys(ctx, projectID)
}

// RevokeSDKKey deletes a key: evaluations with it are refused from then on.
// A suspended organisation can too, as a leaked key shouldn't have to wait.
func (s *Service) RevokeSDKKey(ctx context.Context, projectID, id uuid.UUID) error {
	if _, err := s.project(ctx, projectID); err != nil {
		return err
	}
	return s.store.DeleteSDKKey(ctx, projectID, id)
}

// HashSecret is how a secret is kept: SHA-256, in hex. Secrets are long and
// random, so a slow hash would add nothing.
func HashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
