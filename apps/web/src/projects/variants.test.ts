import { describe, expect, it } from "vitest";
import { booleanVariants, parseVariants } from "./variants";

describe("parseVariants", () => {
  it("gives booleans on and off", () => {
    expect(parseVariants("boolean", "anything")).toEqual({ variants: booleanVariants });
  });
  it.each([
    ["string", '{"a":"x"}'],
    ["integer", '{"small":10}'],
    ["float", '{"low":0.5}'],
    ["object", '{"w":{"t":1}}'],
  ] as const)("accepts %s variants", (type, text) => {
    expect(parseVariants(type, text).variants).toEqual(JSON.parse(text));
  });
  it.each([
    ["string", "nope", /must be JSON/],
    ["string", "[1]", /must be an object/],
    ["string", "{}", /at least one/],
    ["string", '{"a":1}', /isn't a string/],
    ["integer", '{"a":1.5}', /isn't an integer/],
    ["float", '{"a":"1"}', /isn't a float/],
    ["object", '{"a":null}', /isn't an object/],
  ] as const)("rejects %s %s", (type, text, error) => {
    expect(parseVariants(type, text).error).toMatch(error);
  });
});
