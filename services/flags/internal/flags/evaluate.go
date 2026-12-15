package flags

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// Reason says why an evaluation came out as it did: OpenFeature's reasons.
type Reason string

const (
	// Static: the flag is on and serves one variant to everyone.
	Static Reason = "STATIC"
	// Disabled: the flag is off, so the SDK uses the default in the code.
	Disabled Reason = "DISABLED"
)

// Evaluation is one flag's answer for an SDK.
type Evaluation struct {
	Key     string
	Reason  Reason
	Variant string // "" when Disabled
	// Value is the variant's value. HasValue is false when the SDK should
	// use the code default, which OFREP shows by leaving value out.
	Value    any
	HasValue bool
}

// Authenticate returns the SDK key with secret, or ErrUnknownKey.
func (s *Service) Authenticate(ctx context.Context, secret string) (SDKKey, error) {
	if !strings.HasPrefix(secret, SecretPrefix) {
		return SDKKey{}, ErrUnknownKey
	}
	k, err := s.store.SDKKeyByHash(ctx, HashSecret(secret))
	if errors.Is(err, ErrNotFound) {
		return SDKKey{}, ErrUnknownKey
	}
	return k, err
}

// Evaluate evaluates one flag for the key's environment. A flag the
// project doesn't have is ErrNotFound.
//
// The evaluation context isn't used yet: targeting rules and rollouts will
// use it.
func (s *Service) Evaluate(ctx context.Context, key SDKKey, flagKey string) (Evaluation, error) {
	f, err := s.store.Flag(ctx, key.ProjectID, flagKey)
	if err != nil {
		return Evaluation{}, err
	}
	return evaluate(f, key.Environment), nil
}

// EvaluateAll evaluates every flag in the key's project, by key, and
// returns an ETag for them: it changes only when an evaluation does.
func (s *Service) EvaluateAll(ctx context.Context, key SDKKey) ([]Evaluation, string, error) {
	fs, err := s.store.AllFlags(ctx, key.ProjectID)
	if err != nil {
		return nil, "", err
	}
	out := make([]Evaluation, 0, len(fs))
	for _, f := range fs {
		out = append(out, evaluate(f, key.Environment))
	}
	tag, err := etag(out)
	if err != nil {
		return nil, "", err
	}
	return out, tag, nil
}

func evaluate(f Flag, environment string) Evaluation {
	set, ok := f.Environments[environment]
	if !ok || !set.Enabled {
		return Evaluation{Key: f.Key, Reason: Disabled}
	}
	v, ok := f.Variants[set.Variant]
	if !ok {
		// Saving checks this can't happen: defer to the code if it does.
		return Evaluation{Key: f.Key, Reason: Disabled}
	}
	return Evaluation{Key: f.Key, Reason: Static, Variant: set.Variant, Value: v, HasValue: true}
}

// etag hashes the evaluations: json.Marshal sorts map keys, so the same
// evaluations always hash the same.
func etag(evs []Evaluation) (string, error) {
	b, err := json.Marshal(evs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:16]) + `"`, nil
}
