package flags

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Reason says why an evaluation came out as it did: OpenFeature's reasons.
type Reason string

const (
	// Static: the flag is on and serves one variant to everyone.
	Static Reason = "STATIC"
	// TargetingMatch: a rule matched and served one variant.
	TargetingMatch Reason = "TARGETING_MATCH"
	// Split: a rollout put the context's targetingKey in a bucket.
	Split Reason = "SPLIT"
	// Default: the setting has rules, none matched, and its default is one
	// variant.
	Default Reason = "DEFAULT"
	// Disabled: the flag is off, so the SDK uses the default in the code.
	Disabled Reason = "DISABLED"
	// Failed: ErrorCode says why, and the SDK uses the default in the code.
	Failed Reason = "ERROR"
)

// TargetingKeyMissing is OFREP's error for a rollout evaluated without a
// targetingKey (ADR 0027).
const TargetingKeyMissing = "TARGETING_KEY_MISSING"

// Evaluation is one flag's answer for an SDK.
type Evaluation struct {
	Key     string
	Reason  Reason
	Variant string // "" when Disabled or Failed
	// Value is the variant's value. HasValue is false when the SDK should
	// use the code default, which OFREP shows by leaving value out.
	Value    any
	HasValue bool
	// ErrorCode is OFREP's error code when Reason is Failed.
	ErrorCode string
}

// Context is OpenFeature's evaluation context: attributes by name, as
// decoded from JSON, targetingKey among them. It's the customer's users'
// data: used to evaluate, then dropped, never stored or logged (ADR 0007).
type Context map[string]any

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

// Evaluate evaluates one flag for the key's environment and the context. A
// flag the project doesn't have is ErrNotFound.
func (s *Service) Evaluate(ctx context.Context, key SDKKey, flagKey string, ec Context) (Evaluation, error) {
	f, err := s.store.Flag(ctx, key.ProjectID, flagKey)
	if err != nil {
		return Evaluation{}, err
	}
	return evaluate(f, key.Environment, ec), nil
}

// EvaluateAll evaluates every flag in the key's project, by key, and
// returns an ETag for them: it changes only when an evaluation does.
func (s *Service) EvaluateAll(ctx context.Context, key SDKKey, ec Context) ([]Evaluation, string, error) {
	fs, err := s.store.AllFlags(ctx, key.ProjectID)
	if err != nil {
		return nil, "", err
	}
	out := make([]Evaluation, 0, len(fs))
	for _, f := range fs {
		out = append(out, evaluate(f, key.Environment, ec))
	}
	tag, err := etag(out)
	if err != nil {
		return nil, "", err
	}
	return out, tag, nil
}

// evaluate follows ADR 0027: off, then the first rule that matches, then
// the default.
func evaluate(f Flag, environment string, ec Context) Evaluation {
	set, ok := f.Environments[environment]
	if !ok || !set.Enabled {
		return Evaluation{Key: f.Key, Reason: Disabled}
	}
	for _, r := range set.Rules {
		if matchesAll(r.Conditions, ec) {
			return serve(f, r.Serve, TargetingMatch, ec)
		}
	}
	reason := Static
	if len(set.Rules) > 0 {
		reason = Default
	}
	return serve(f, Serve{Variant: set.Variant, Rollout: set.Rollout}, reason, ec)
}

// serve answers with one variant, with reason, or with a rollout's.
func serve(f Flag, sv Serve, reason Reason, ec Context) Evaluation {
	name := sv.Variant
	if len(sv.Rollout) > 0 {
		key, _ := ec["targetingKey"].(string)
		if key == "" {
			return Evaluation{Key: f.Key, Reason: Failed, ErrorCode: TargetingKeyMissing}
		}
		name, reason = pick(sv.Rollout, bucket(f.Key, f.Salt, key)), Split
	}
	v, ok := f.Variants[name]
	if !ok {
		// Saving checks this can't happen: defer to the code if it does.
		return Evaluation{Key: f.Key, Reason: Disabled}
	}
	return Evaluation{Key: f.Key, Reason: reason, Variant: name, Value: v, HasValue: true}
}

// bucket puts a targetingKey in one of Buckets for a flag: always the same
// one for the same flag, salt and key.
func bucket(flagKey, salt, targetingKey string) int {
	sum := sha256.Sum256([]byte(flagKey + "\x00" + salt + "\x00" + targetingKey))
	return int(binary.BigEndian.Uint64(sum[:8]) % Buckets)
}

// pick finds the share b falls in. Shares take the buckets in order, so
// raising one's weight only moves keys into it.
func pick(rollout []Share, b int) string {
	upTo := 0
	for _, sh := range rollout {
		upTo += sh.Weight
		if b < upTo {
			return sh.Variant
		}
	}
	// Weights add up to Buckets, which saving checks: not reached.
	return rollout[len(rollout)-1].Variant
}

func matchesAll(conditions []Condition, ec Context) bool {
	for _, c := range conditions {
		if !matches(c, ec) {
			return false
		}
	}
	return true
}

// matches reports whether the context's attribute matches any of the
// values. A missing attribute, or one of the wrong type, doesn't match, for
// NotIn too.
func matches(c Condition, ec Context) bool {
	got, ok := ec[c.Attribute]
	if !ok || got == nil {
		return false
	}
	switch c.Operator {
	case In:
		return slices.ContainsFunc(c.Values, func(v any) bool { return equal(got, v) })
	case NotIn:
		if !scalar(got) {
			return false
		}
		return !slices.ContainsFunc(c.Values, func(v any) bool { return equal(got, v) })
	case StartsWith:
		return anyString(got, c.Values, strings.HasPrefix)
	case EndsWith:
		return anyString(got, c.Values, strings.HasSuffix)
	case Contains:
		return anyString(got, c.Values, strings.Contains)
	case LessThan, LessThanOrEqual, GreaterThan, GreaterThanOrEqual:
		n, ok := got.(float64)
		if !ok {
			return false
		}
		return slices.ContainsFunc(c.Values, func(v any) bool {
			m, ok := v.(float64)
			if !ok {
				return false
			}
			switch c.Operator {
			case LessThan:
				return n < m
			case LessThanOrEqual:
				return n <= m
			case GreaterThan:
				return n > m
			default:
				return n >= m
			}
		})
	}
	return false
}

func scalar(v any) bool {
	switch v.(type) {
	case string, float64, bool:
		return true
	}
	return false
}

// equal compares two JSON scalars of the same type.
func equal(a, b any) bool {
	return scalar(a) && a == b
}

func anyString(got any, values []any, match func(s, part string) bool) bool {
	s, ok := got.(string)
	if !ok {
		return false
	}
	return slices.ContainsFunc(values, func(v any) bool {
		part, ok := v.(string)
		return ok && match(s, part)
	})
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
