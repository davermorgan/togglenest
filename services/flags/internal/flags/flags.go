// Package flags holds the flags service's rules: projects and their
// environments, flags and their variants, SDK keys, and evaluating flags for
// OpenFeature (ADR 0001). Storage is behind Store, and who belongs to which
// organisation is asked of the identity service, behind Members.
package flags

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Environment is where flags are served, like development or production.
// Each has its own on/off and variant for every flag, and its own SDK keys.
type Environment struct {
	Key  string
	Name string
}

// DefaultEnvironments are every new project's environments.
var DefaultEnvironments = []Environment{
	{Key: "development", Name: "Development"},
	{Key: "production", Name: "Production"},
}

// Project belongs to an organisation and holds its flags.
type Project struct {
	ID             uuid.UUID
	OrganisationID uuid.UUID
	Name           string
	Environments   []Environment
	CreatedAt      time.Time
}

// HasEnvironment reports whether the project has an environment with key.
func (p Project) HasEnvironment(key string) bool {
	for _, e := range p.Environments {
		if e.Key == key {
			return true
		}
	}
	return false
}

// Type is a flag's type: OpenFeature's flag types. Every variant's value is
// of it.
type Type string

const (
	Boolean Type = "boolean"
	String  Type = "string"
	Integer Type = "integer"
	Float   Type = "float"
	Object  Type = "object"
)

// Setting is how one environment serves a flag (ADR 0027).
type Setting struct {
	// Enabled: off, evaluations defer to the code's default, whatever the
	// rules say.
	Enabled bool
	// Variant is served to everyone no rule matches, unless Rollout is set.
	Variant string
	// Rollout, if set, is served to everyone no rule matches instead.
	Rollout []Share
	// Rules are tried in order: the first whose conditions all match serves.
	Rules []Rule
}

// Rule serves something to evaluations whose context matches all its
// conditions.
type Rule struct {
	Name       string
	Conditions []Condition
	Serve      Serve
}

// Serve is one variant, or a rollout: exactly one of them.
type Serve struct {
	Variant string
	Rollout []Share
}

// Share is one variant's part of a rollout, in tenths of a percent.
type Share struct {
	Variant string
	Weight  int
}

// Condition compares one attribute of the evaluation context with values.
type Condition struct {
	Attribute string
	Operator  Operator
	// Values are strings, float64s or bools, as decoded from JSON.
	Values []any
}

// Operator is how a condition compares.
type Operator string

const (
	In                 Operator = "in"
	NotIn              Operator = "notIn"
	StartsWith         Operator = "startsWith"
	EndsWith           Operator = "endsWith"
	Contains           Operator = "contains"
	LessThan           Operator = "lessThan"
	LessThanOrEqual    Operator = "lessThanOrEqual"
	GreaterThan        Operator = "greaterThan"
	GreaterThanOrEqual Operator = "greaterThanOrEqual"
)

// Limits on a setting (ADR 0027), so it stays small and quick to evaluate.
const (
	MaxRules      = 25
	MaxConditions = 10
	MaxValues     = 100
	// Buckets is what a rollout's weights add up to: tenths of a percent.
	Buckets = 1000
)

// Flag is one feature flag in a project.
type Flag struct {
	ProjectID   uuid.UUID
	Key         string
	Name        string
	Description string
	Type        Type
	// Variants are the flag's values by name, as decoded from JSON: bool,
	// string, float64, map[string]any or []any.
	Variants map[string]any
	// Environments are the settings for each of the project's environments.
	Environments map[string]Setting
	// Salt goes into rollouts' hashes, so users don't land in the same
	// bucket for every flag. Random, set when the flag's made or next saved.
	Salt string
	// Version starts at 1 and goes up by one with every change.
	Version   int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SDKKey lets an OpenFeature SDK evaluate one environment's flags. Only the
// secret's hash is kept.
type SDKKey struct {
	ID          uuid.UUID
	ProjectID   uuid.UUID
	Environment string
	Name        string
	// Hint is the secret's first characters, to tell keys apart.
	Hint string
	// Hash is the secret's SHA-256, in hex.
	Hash      string
	CreatedAt time.Time
	// LastUsedAt is nil if no app has used it.
	LastUsedAt *time.Time
	// Revoked is set if an operator stopped it from working.
	Revoked *Revocation
}

// Revocation is when an operator stopped an SDK key from working, and why,
// for its project's members to see.
type Revocation struct {
	At     time.Time
	Reason string
}

// Membership is the caller's place in an organisation.
type Membership struct {
	Role string
	// Suspended is whether nobody may change what the organisation has.
	Suspended bool
}

// Usage is how many organisations have a project, an SDK key, and an app
// that has asked for its flags.
type Usage struct {
	WithProject, WithSDKKey, Evaluating int
}

// Page is a page of a list.
type Page[T any] struct {
	Items      []T
	NextCursor string // "" on the last page
}

// Store keeps projects, flags and SDK keys.
type Store interface {
	// Ping is nil if the database answers.
	Ping(ctx context.Context) error
	CreateProject(ctx context.Context, p Project) error
	// Project returns ErrNotFound if there's no such project.
	Project(ctx context.Context, id uuid.UUID) (Project, error)
	// Projects lists an organisation's projects, oldest first.
	Projects(ctx context.Context, organisationID uuid.UUID, limit int, cursor string) (Page[Project], error)

	// CreateFlag returns ErrFlagExists if the project has the key already.
	CreateFlag(ctx context.Context, f Flag) error
	// Flag returns ErrNotFound if the project has no such flag.
	Flag(ctx context.Context, projectID uuid.UUID, key string) (Flag, error)
	// Flags lists a project's flags by key.
	Flags(ctx context.Context, projectID uuid.UUID, limit int, cursor string) (Page[Flag], error)
	// AllFlags returns every flag in a project, by key, for evaluating them
	// all at once.
	AllFlags(ctx context.Context, projectID uuid.UUID) ([]Flag, error)
	// UpdateFlag saves f if the stored flag's version is basedOn, and
	// returns ErrVersionConflict if it isn't, or ErrNotFound.
	UpdateFlag(ctx context.Context, f Flag, basedOn int) error
	// DeleteFlag returns ErrNotFound if there's no such flag.
	DeleteFlag(ctx context.Context, projectID uuid.UUID, key string) error

	CreateSDKKey(ctx context.Context, k SDKKey) error
	// SDKKeys lists a project's keys, oldest first.
	SDKKeys(ctx context.Context, projectID uuid.UUID) ([]SDKKey, error)
	// SDKKeyByHash returns ErrNotFound if no working key has the hash.
	SDKKeyByHash(ctx context.Context, hash string) (SDKKey, error)
	// AddCounts adds to the evaluation requests saved for each key and day,
	// and moves when each key was last used on.
	AddCounts(ctx context.Context, counts []KeyCount) error
	// EvaluationCounts lists the MostCounted organisations or projects with
	// the most requests in the days from a day on.
	EvaluationCounts(ctx context.Context, byProject bool, from time.Time, days int) ([]EvaluationCount, error)
	// Limits returns an organisation's own limits, if it has any.
	Limits(ctx context.Context, organisationID uuid.UUID) (Limits, error)
	// ProjectLimits is Limits, for the organisation a project is in.
	ProjectLimits(ctx context.Context, projectID uuid.UUID) (Limits, error)
	// SetLimits replaces an organisation's own limits and saves the action,
	// all or nothing.
	SetLimits(ctx context.Context, organisationID uuid.UUID, own Limits, action Action) error
	// CountProjects, CountFlags and CountSDKKeys count what there is. Keys
	// an operator revoked aren't counted.
	CountProjects(ctx context.Context, organisationID uuid.UUID) (int, error)
	CountFlags(ctx context.Context, projectID uuid.UUID) (int, error)
	CountSDKKeys(ctx context.Context, projectID uuid.UUID) (int, error)
	// Usage counts which of the organisations have made something.
	Usage(ctx context.Context, organisationIDs []uuid.UUID) (Usage, error)
	// FindSDKKey is SDKKeyByHash, but finds revoked keys too.
	FindSDKKey(ctx context.Context, hash string) (SDKKey, error)
	// SDKKey returns ErrNotFound if there's no such key.
	SDKKey(ctx context.Context, id uuid.UUID) (SDKKey, error)
	// RevokeSDKKey stops a key from working from the action's time, and
	// saves the action, all or nothing. It returns ErrNotFound, or
	// ErrAlreadyRevoked.
	RevokeSDKKey(ctx context.Context, id uuid.UUID, action Action) (SDKKey, error)
	// RemoveOrganisation deletes an organisation's projects, their flags,
	// SDK keys, evaluation counts and limits, and saves the action, all or nothing. It reports
	// whether there was anything; if not, it saves nothing.
	RemoveOrganisation(ctx context.Context, id uuid.UUID, action Action) (bool, error)
	// Actions lists what operators did, newest first.
	Actions(ctx context.Context, limit int, cursor string) (Page[Action], error)
	// DeleteSDKKey returns ErrNotFound if the project has no such key.
	DeleteSDKKey(ctx context.Context, projectID, id uuid.UUID) error
}

// Members says what the caller in ctx may do in an organisation: the
// identity service's answer, asked as the caller (ADR 0005).
type Members interface {
	// Membership returns ErrNotMember if the caller isn't in the
	// organisation, and ErrAccountSuspended if they may not do anything.
	Membership(ctx context.Context, organisationID uuid.UUID) (Membership, error)
	// CheckOperator returns an *operator.Denied unless the caller runs the
	// deployment (ADR 0029).
	CheckOperator(ctx context.Context) error
}

var (
	ErrNotFound  = errors.New("not found")
	ErrNotMember = errors.New("not a member")
	// ErrAccountSuspended and ErrOrganisationSuspended: operators have
	// stopped the caller from doing anything, or anyone from changing what
	// the organisation has (ADR 0030).
	ErrAccountSuspended      = errors.New("the caller's account is suspended")
	ErrOrganisationSuspended = errors.New("the organisation is suspended")
	ErrFlagExists            = errors.New("flag exists")
	ErrVersionConflict       = errors.New("version conflict")
	ErrInvalidCursor         = errors.New("invalid cursor")
	// ErrAlreadyRevoked: an operator has already revoked the SDK key.
	ErrAlreadyRevoked = errors.New("already revoked")
	// ErrUnknownKey: the SDK key isn't one, or was revoked.
	ErrUnknownKey = errors.New("unknown SDK key")
)

// FieldError is one problem with a request, by field, like
// variants.on or environments.production.variant.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError lists what's wrong with a request.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	if len(e.Fields) == 0 {
		return "invalid"
	}
	return e.Fields[0].Field + " " + e.Fields[0].Message
}

func (e *ValidationError) add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}
