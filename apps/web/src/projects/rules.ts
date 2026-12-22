import type { Condition, FlagEnvironment, Operator, Rollout, Rule, Serve } from "../api/generated/flags";

// Helpers for the targeting editor (ADR 0027): conditions' values as text,
// what operators are called, and checks before saving.

export const operatorLabels: Record<Operator, string> = {
  in: "is one of",
  notIn: "is none of",
  startsWith: "starts with",
  endsWith: "ends with",
  contains: "contains",
  lessThan: "is less than",
  lessThanOrEqual: "is at most",
  greaterThan: "is more than",
  greaterThanOrEqual: "is at least",
};

const comparisons: Operator[] = ["lessThan", "lessThanOrEqual", "greaterThan", "greaterThanOrEqual"];
const stringOperators: Operator[] = ["startsWith", "endsWith", "contains"];

export type Value = string | number | boolean;

// Values are typed separated by commas. For "is one of" and "is none of",
// numbers and true or false match numbers and booleans; quotes make them
// text, as do quotes round anything with a comma.
export function parseValues(operator: Operator, text: string): Value[] {
  const tokens = text.match(/\s*"(?:[^"\\]|\\.)*"\s*|[^,]+/g) ?? [];
  const values: Value[] = [];
  for (const raw of tokens) {
    const token = raw.trim();
    if (token === "") continue;
    if (token.startsWith('"') && token.endsWith('"') && token.length >= 2) {
      try {
        values.push(JSON.parse(token) as string);
      } catch {
        values.push(token.slice(1, -1));
      }
      continue;
    }
    if (stringOperators.includes(operator)) {
      values.push(token);
    } else if (comparisons.includes(operator)) {
      values.push(Number(token));
    } else if (token === "true" || token === "false") {
      values.push(token === "true");
    } else if (/^-?\d+(\.\d+)?$/.test(token)) {
      values.push(Number(token));
    } else {
      values.push(token);
    }
  }
  return values;
}

export function formatValues(operator: Operator, values: unknown[]): string {
  return values
    .map((v) => {
      if (typeof v !== "string") return String(v);
      const needsQuotes =
        v.includes(",") ||
        v !== v.trim() ||
        (!stringOperators.includes(operator) && (v === "true" || v === "false" || /^-?\d+(\.\d+)?$/.test(v)));
      return needsQuotes ? JSON.stringify(v) : v;
    })
    .join(", ");
}

// What's wrong with a condition, if anything, in words for its row.
export function conditionProblem(c: Condition): string | undefined {
  if (c.attribute.trim() === "") return "Say which attribute to compare.";
  if (c.values.length === 0) return "Add at least one value.";
  if (c.values.length > 100) return "At most 100 values.";
  if (comparisons.includes(c.operator)) {
    if (c.values.length !== 1 || typeof c.values[0] !== "number" || Number.isNaN(c.values[0])) {
      return "Compare with one number.";
    }
  }
  return undefined;
}

// Rollouts are edited in percent, to one decimal place, and stored in
// tenths of a percent.
export function toWeight(percent: number): number {
  return Math.round(percent * 10);
}

export function toPercent(weight: number): number {
  return weight / 10;
}

export function rolloutProblem(rollout: Rollout): string | undefined {
  const total = rollout.reduce((sum, s) => sum + s.weight, 0);
  if (total !== 1000) return `The shares add up to ${toPercent(total)}%, not 100%.`;
  return undefined;
}

export function serveProblem(serve: Serve): string | undefined {
  return serve.rollout ? rolloutProblem(serve.rollout) : undefined;
}

// Everything wrong with a setting's targeting, for the Save button.
export function settingProblems(rules: Rule[], rollout: Rollout | undefined): string[] {
  const problems: string[] = [];
  rules.forEach((r, i) => {
    const name = r.name?.trim() ? `"${r.name.trim()}"` : `Rule ${i + 1}`;
    if (r.conditions.length === 0) problems.push(`${name} needs a condition.`);
    r.conditions.forEach((c) => {
      const p = conditionProblem(c);
      if (p) problems.push(`${name}: ${p}`);
    });
    const p = serveProblem(r.serve);
    if (p) problems.push(`${name}: ${p}`);
  });
  if (rollout) {
    const p = rolloutProblem(rollout);
    if (p) problems.push(`Everyone else: ${p}`);
  }
  return problems;
}

// A boolean flag's rollout, as how much of it has hatched: the share of the
// variant whose value is true.
export function hatchedRollout(percent: number, on: string, off: string): Rollout {
  const weight = Math.min(1000, Math.max(0, toWeight(percent)));
  return [
    { variant: on, weight },
    { variant: off, weight: 1000 - weight },
  ];
}

// How much of a boolean flag's rollout has hatched, if it's one made by
// hatchedRollout.
export function hatchedPercent(rollout: Rollout, on: string): number | undefined {
  const share = rollout.find((s) => s.variant === on);
  return share ? toPercent(share.weight) : undefined;
}

// One line for the flag table, saying what targeting there is. on is a
// boolean flag's true variant.
export function summary(setting: FlagEnvironment, on?: string): string | undefined {
  const parts: string[] = [];
  const rules = setting.rules?.length ?? 0;
  if (rules > 0) parts.push(rules === 1 ? "1 rule" : `${rules} rules`);
  if (setting.rollout) {
    const percent = on === undefined ? undefined : hatchedPercent(setting.rollout, on);
    parts.push(percent === undefined ? "a rollout" : `${percent}% hatched`);
  }
  return parts.length > 0 ? parts.join(" · ") : undefined;
}
