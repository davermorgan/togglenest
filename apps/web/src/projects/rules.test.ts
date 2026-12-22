import { describe, expect, it } from "vitest";
import {
  conditionProblem,
  formatValues,
  hatchedPercent,
  hatchedRollout,
  parseValues,
  settingProblems,
  summary,
  toWeight,
} from "./rules";

describe("condition values", () => {
  it("reads numbers and booleans for is one of, and quotes for text", () => {
    expect(parseValues("in", "pro, team")).toEqual(["pro", "team"]);
    expect(parseValues("in", "1, 2.5, -3, true, false")).toEqual([1, 2.5, -3, true, false]);
    expect(parseValues("in", '"1", "true", "a, b"')).toEqual(["1", "true", "a, b"]);
    expect(parseValues("notIn", " , x ,")).toEqual(["x"]);
    expect(parseValues("in", '"bad \\x"')).toEqual(["bad \\x"]);
  });

  it("keeps text as text for the string operators, and numbers for comparisons", () => {
    expect(parseValues("startsWith", "1, true")).toEqual(["1", "true"]);
    expect(parseValues("endsWith", '"@x.com"')).toEqual(["@x.com"]);
    expect(parseValues("lessThan", "10")).toEqual([10]);
    expect(parseValues("greaterThan", "ten")).toEqual([NaN]);
  });

  it("writes them back so they read the same", () => {
    const values = ["pro", "1", "true", "a, b", " padded", 2, false];
    const text = formatValues("in", values);
    expect(text).toBe('pro, "1", "true", "a, b", " padded", 2, false');
    expect(parseValues("in", text)).toEqual(values);
    expect(formatValues("startsWith", ["1", "true"])).toBe("1, true");
  });

  it("says what's wrong with a condition", () => {
    expect(conditionProblem({ attribute: " ", operator: "in", values: ["x"] })).toMatch(/attribute/);
    expect(conditionProblem({ attribute: "a", operator: "in", values: [] })).toMatch(/at least one/);
    expect(conditionProblem({ attribute: "a", operator: "in", values: Array(101).fill("x") })).toMatch(/100/);
    expect(conditionProblem({ attribute: "a", operator: "lessThan", values: [1, 2] })).toMatch(/one number/);
    expect(conditionProblem({ attribute: "a", operator: "lessThan", values: [NaN] })).toMatch(/one number/);
    expect(conditionProblem({ attribute: "a", operator: "lessThan", values: [3] })).toBeUndefined();
  });
});

describe("rollouts", () => {
  it("are tenths of a percent", () => {
    expect(toWeight(12.5)).toBe(125);
    expect(hatchedRollout(10, "on", "off")).toEqual([
      { variant: "on", weight: 100 },
      { variant: "off", weight: 900 },
    ]);
    expect(hatchedRollout(150, "on", "off")[0]!.weight).toBe(1000);
    expect(hatchedRollout(-5, "on", "off")[0]!.weight).toBe(0);
    expect(hatchedPercent([{ variant: "on", weight: 255 }], "on")).toBe(25.5);
    expect(hatchedPercent([{ variant: "a", weight: 1000 }], "on")).toBeUndefined();
  });

  it("are checked with the rules before saving", () => {
    const rule = { conditions: [{ attribute: "plan", operator: "in" as const, values: ["pro"] }], serve: { variant: "on" } };
    expect(settingProblems([rule], undefined)).toEqual([]);
    expect(
      settingProblems(
        [
          { ...rule, name: "Team", serve: { rollout: [{ variant: "on", weight: 400 }] } },
          { conditions: [], serve: { variant: "on" } },
          { conditions: [{ attribute: "", operator: "in", values: ["x"] }], serve: { variant: "on" } },
        ],
        [{ variant: "on", weight: 999 }],
      ),
    ).toEqual([
      '"Team": The shares add up to 40%, not 100%.',
      "Rule 2 needs a condition.",
      "Rule 3: Say which attribute to compare.",
      "Everyone else: The shares add up to 99.9%, not 100%.",
    ]);
  });
});

describe("summary", () => {
  it("says what targeting there is", () => {
    expect(summary({ enabled: true, variant: "on" }, "on")).toBeUndefined();
    const rule = { conditions: [{ attribute: "a", operator: "in" as const, values: ["x"] }], serve: { variant: "on" } };
    expect(summary({ enabled: true, variant: "on", rules: [rule] }, "on")).toBe("1 rule");
    expect(summary({ enabled: true, variant: "on", rules: [rule, rule], rollout: hatchedRollout(10, "on", "off") }, "on")).toBe(
      "2 rules · 10% hatched",
    );
    expect(summary({ enabled: true, variant: "a", rollout: [{ variant: "a", weight: 1000 }] })).toBe("a rollout");
  });
});
