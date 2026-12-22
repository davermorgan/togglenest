package flags

import (
	"fmt"
	"testing"
)

// Targeting (ADR 0027): rules, rollouts and their reasons.

func plan() Flag {
	return Flag{
		Key: "new-checkout", Salt: "salt", Type: String,
		Variants: map[string]any{"a": "A", "b": "B", "c": "C"},
		Environments: map[string]Setting{
			"production": {Enabled: true, Variant: "a"},
		},
	}
}

func withSetting(set Setting) Flag {
	f := plan()
	f.Environments["production"] = set
	return f
}

func TestEvaluateRules(t *testing.T) {
	team := Rule{Name: "Team", Conditions: []Condition{{Attribute: "email", Operator: EndsWith, Values: []any{"@togglenest.com"}}}, Serve: Serve{Variant: "b"}}
	pro := Rule{Conditions: []Condition{{Attribute: "plan", Operator: In, Values: []any{"pro", "team"}}}, Serve: Serve{Variant: "c"}}
	f := withSetting(Setting{Enabled: true, Variant: "a", Rules: []Rule{team, pro}})

	cases := []struct {
		name    string
		ec      Context
		variant string
		reason  Reason
	}{
		{"first rule", Context{"email": "sam@togglenest.com", "plan": "pro"}, "b", TargetingMatch},
		{"second rule", Context{"email": "sam@example.com", "plan": "team"}, "c", TargetingMatch},
		{"no rule", Context{"email": "sam@example.com"}, "a", Default},
		{"no context", nil, "a", Default},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev := evaluate(f, "production", c.ec)
			if ev.Variant != c.variant || ev.Reason != c.reason || !ev.HasValue {
				t.Fatalf("got %+v, want %s %s", ev, c.variant, c.reason)
			}
		})
	}

	// Off wins over the rules.
	off := withSetting(Setting{Enabled: false, Variant: "a", Rules: []Rule{team}})
	if ev := evaluate(off, "production", Context{"email": "sam@togglenest.com"}); ev.Reason != Disabled || ev.HasValue {
		t.Fatalf("off = %+v", ev)
	}
	// An environment the flag has no setting for is off.
	if ev := evaluate(f, "staging", nil); ev.Reason != Disabled {
		t.Fatalf("no setting = %+v", ev)
	}
	// Without rules, one variant is STATIC, as before rules came.
	if ev := evaluate(plan(), "production", nil); ev.Reason != Static || ev.Variant != "a" {
		t.Fatalf("static = %+v", ev)
	}
	// A variant that's gone defers to the code.
	gone := withSetting(Setting{Enabled: true, Variant: "z"})
	if ev := evaluate(gone, "production", nil); ev.Reason != Disabled || ev.HasValue {
		t.Fatalf("missing variant = %+v", ev)
	}
}

func TestConditions(t *testing.T) {
	cases := []struct {
		op     Operator
		values []any
		got    any
		want   bool
	}{
		{In, []any{"pro", "team"}, "team", true},
		{In, []any{"pro"}, "free", false},
		{In, []any{1.0, 2.0}, 2.0, true},
		{In, []any{true}, true, true},
		{In, []any{"1"}, 1.0, false}, // types must match
		{In, []any{"x"}, map[string]any{"a": 1.0}, false},
		{NotIn, []any{"free"}, "pro", true},
		{NotIn, []any{"free"}, "free", false},
		{NotIn, []any{"free"}, []any{"pro"}, false}, // not a scalar
		{StartsWith, []any{"sam", 1.0}, "sam@x", true},
		{StartsWith, []any{"sam"}, "pat@x", false},
		{EndsWith, []any{"@x"}, "sam@x", true},
		{Contains, []any{"@"}, "sam@x", true},
		{Contains, []any{"@"}, 1.0, false},
		{LessThan, []any{10.0}, 9.0, true},
		{LessThan, []any{10.0}, 10.0, false},
		{LessThanOrEqual, []any{10.0}, 10.0, true},
		{GreaterThan, []any{10.0}, 11.0, true},
		{GreaterThanOrEqual, []any{10.0}, 10.0, true},
		{GreaterThanOrEqual, []any{10.0}, 9.0, false},
		{GreaterThan, []any{"10"}, 11.0, false},
		{GreaterThan, []any{10.0}, "11", false},
		{Operator("regex"), []any{".*"}, "x", false},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s %v %v", c.op, c.values, c.got), func(t *testing.T) {
			cond := Condition{Attribute: "a", Operator: c.op, Values: c.values}
			if got := matches(cond, Context{"a": c.got}); got != c.want {
				t.Fatalf("matches = %v", got)
			}
		})
	}
	// Missing or null never matches, for notIn too.
	for _, ec := range []Context{{}, {"a": nil}} {
		if matches(Condition{Attribute: "a", Operator: NotIn, Values: []any{"x"}}, ec) {
			t.Fatalf("notIn matched %v", ec)
		}
	}
}

func TestRollouts(t *testing.T) {
	split := []Share{{Variant: "b", Weight: 100}, {Variant: "a", Weight: 900}}
	f := withSetting(Setting{Enabled: true, Variant: "a", Rollout: split})

	// The same key always gets the same variant.
	first := evaluate(f, "production", Context{"targetingKey": "user-1"})
	if first.Reason != Split || !first.HasValue {
		t.Fatalf("rollout = %+v", first)
	}
	for range 5 {
		if again := evaluate(f, "production", Context{"targetingKey": "user-1"}); again.Variant != first.Variant {
			t.Fatal("same key, different variant")
		}
	}

	// About 10% get b.
	counts := map[string]int{}
	for i := range 10000 {
		counts[evaluate(f, "production", Context{"targetingKey": fmt.Sprintf("user-%d", i)}).Variant]++
	}
	if counts["b"] < 800 || counts["b"] > 1200 {
		t.Fatalf("10%% split gave %v", counts)
	}

	// Raising b to 20% keeps everyone who had it.
	wider := withSetting(Setting{Enabled: true, Variant: "a", Rollout: []Share{{Variant: "b", Weight: 200}, {Variant: "a", Weight: 800}}})
	for i := range 2000 {
		ec := Context{"targetingKey": fmt.Sprintf("user-%d", i)}
		if evaluate(f, "production", ec).Variant == "b" && evaluate(wider, "production", ec).Variant != "b" {
			t.Fatalf("user-%d left b when it grew", i)
		}
	}

	// The salt reshuffles: other flags don't put the same people first.
	other := withSetting(Setting{Enabled: true, Variant: "a", Rollout: split})
	other.Salt = "other"
	same := 0
	for i := range 1000 {
		ec := Context{"targetingKey": fmt.Sprintf("user-%d", i)}
		if evaluate(f, "production", ec).Variant == "b" && evaluate(other, "production", ec).Variant == "b" {
			same++
		}
	}
	if same > 40 {
		t.Fatalf("%d of ~100 users in b for both flags", same)
	}

	// Without a targetingKey, the SDK is told so and uses its default.
	for _, ec := range []Context{nil, {"targetingKey": ""}, {"targetingKey": 7.0}} {
		ev := evaluate(f, "production", ec)
		if ev.Reason != Failed || ev.ErrorCode != TargetingKeyMissing || ev.HasValue {
			t.Fatalf("no key %v = %+v", ec, ev)
		}
	}

	// A rule can serve a rollout: reason SPLIT.
	ruled := withSetting(Setting{Enabled: true, Variant: "a", Rules: []Rule{{
		Conditions: []Condition{{Attribute: "plan", Operator: In, Values: []any{"pro"}}},
		Serve:      Serve{Rollout: []Share{{Variant: "c", Weight: 1000}}},
	}}})
	if ev := evaluate(ruled, "production", Context{"plan": "pro", "targetingKey": "u"}); ev.Reason != Split || ev.Variant != "c" {
		t.Fatalf("rule rollout = %+v", ev)
	}

	// pick falls back to the last share if weights fall short.
	if got := pick([]Share{{Variant: "a", Weight: 0}, {Variant: "b", Weight: 0}}, 500); got != "b" {
		t.Fatalf("pick = %s", got)
	}
}

func TestCheckSetting(t *testing.T) {
	variants := map[string]any{"a": true, "b": false}
	cond := Condition{Attribute: "plan", Operator: In, Values: []any{"pro"}}
	ok := Setting{Enabled: true, Variant: "a", Rollout: []Share{{Variant: "a", Weight: 500}, {Variant: "b", Weight: 500}},
		Rules: []Rule{{Conditions: []Condition{cond}, Serve: Serve{Variant: "b"}}}}
	ve := &ValidationError{}
	checkSetting(ve, "e", variants, ok)
	if ve.orNil() != nil {
		t.Fatalf("valid setting: %v", ve.Fields)
	}

	many := make([]Rule, MaxRules+1)
	for i := range many {
		many[i] = Rule{Conditions: []Condition{cond}, Serve: Serve{Variant: "a"}}
	}
	tooManyValues := make([]any, MaxValues+1)
	for i := range tooManyValues {
		tooManyValues[i] = "x"
	}
	cases := []struct {
		name  string
		set   Setting
		field string
	}{
		{"unknown variant", Setting{Variant: "z"}, "e.variant"},
		{"empty rollout", Setting{Variant: "a", Rollout: []Share{}}, "e.rollout"},
		{"rollout short", Setting{Variant: "a", Rollout: []Share{{Variant: "a", Weight: 400}}}, "e.rollout"},
		{"rollout unknown", Setting{Variant: "a", Rollout: []Share{{Variant: "z", Weight: 1000}}}, "e.rollout.0.variant"},
		{"rollout twice", Setting{Variant: "a", Rollout: []Share{{Variant: "a", Weight: 500}, {Variant: "a", Weight: 500}}}, "e.rollout.1.variant"},
		{"rollout weight", Setting{Variant: "a", Rollout: []Share{{Variant: "a", Weight: 1001}, {Variant: "b", Weight: -1}}}, "e.rollout.0.weight"},
		{"too many rules", Setting{Variant: "a", Rules: many}, "e.rules"},
		{"no conditions", Setting{Variant: "a", Rules: []Rule{{Serve: Serve{Variant: "a"}}}}, "e.rules.0.conditions"},
		{"both", Setting{Variant: "a", Rules: []Rule{{Conditions: []Condition{cond}, Serve: Serve{Variant: "a", Rollout: []Share{{Variant: "a", Weight: 1000}}}}}}, "e.rules.0.serve"},
		{"serve unknown", Setting{Variant: "a", Rules: []Rule{{Conditions: []Condition{cond}, Serve: Serve{Variant: "z"}}}}, "e.rules.0.serve.variant"},
		{"serve rollout", Setting{Variant: "a", Rules: []Rule{{Conditions: []Condition{cond}, Serve: Serve{Rollout: []Share{{Variant: "a", Weight: 1}}}}}}, "e.rules.0.serve.rollout"},
		{"no attribute", rule(Condition{Operator: In, Values: []any{"x"}}), "e.rules.0.conditions.0.attribute"},
		{"no values", rule(Condition{Attribute: "a", Operator: In}), "e.rules.0.conditions.0.values"},
		{"too many values", rule(Condition{Attribute: "a", Operator: In, Values: tooManyValues}), "e.rules.0.conditions.0.values"},
		{"in an object", rule(Condition{Attribute: "a", Operator: In, Values: []any{map[string]any{}}}), "e.rules.0.conditions.0.values"},
		{"startsWith a number", rule(Condition{Attribute: "a", Operator: StartsWith, Values: []any{1.0}}), "e.rules.0.conditions.0.values"},
		{"two numbers", rule(Condition{Attribute: "a", Operator: LessThan, Values: []any{1.0, 2.0}}), "e.rules.0.conditions.0.values"},
		{"less than a string", rule(Condition{Attribute: "a", Operator: LessThan, Values: []any{"1"}}), "e.rules.0.conditions.0.values"},
		{"unknown operator", rule(Condition{Attribute: "a", Operator: "regex", Values: []any{"x"}}), "e.rules.0.conditions.0.operator"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ve := &ValidationError{}
			checkSetting(ve, "e", variants, c.set)
			for _, f := range ve.Fields {
				if f.Field == c.field {
					return
				}
			}
			t.Fatalf("want %s in %+v", c.field, ve.Fields)
		})
	}
}

func rule(c Condition) Setting {
	return Setting{Variant: "a", Rules: []Rule{{Conditions: []Condition{c}, Serve: Serve{Variant: "a"}}}}
}
