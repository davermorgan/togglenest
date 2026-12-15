import type { FlagType, Variants } from "../api/generated/flags";

// Turns the variants typed into the new flag form into the API's map, or
// says what's wrong. Booleans don't need typing: they're on and off.

export type ParsedVariants = { variants: Variants; error?: undefined } | { variants?: undefined; error: string };

export const booleanVariants: Variants = { on: true, off: false };

export const variantExamples: Record<Exclude<FlagType, "boolean">, string> = {
  string: '{ "control": "Buy now", "treatment": "Add to basket" }',
  integer: '{ "small": 10, "large": 50 }',
  float: '{ "low": 0.1, "high": 0.5 }',
  object: '{ "winter": { "text": "Snow!" } }',
};

export function parseVariants(type: FlagType, text: string): ParsedVariants {
  if (type === "boolean") return { variants: booleanVariants };
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    return { error: "Variants must be JSON: an object of names and values." };
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    return { error: "Variants must be an object of names and values." };
  }
  const entries = Object.entries(parsed);
  if (entries.length === 0) return { error: "Add at least one variant." };
  for (const [name, value] of entries) {
    if (!fits(type, value)) return { error: `Variant ${name} isn't ${article(type)} ${type}.` };
  }
  return { variants: parsed as Variants };
}

function fits(type: FlagType, value: unknown): boolean {
  switch (type) {
    case "string":
      return typeof value === "string";
    case "integer":
      return Number.isInteger(value);
    case "float":
      return typeof value === "number";
    default:
      return typeof value === "object" && value !== null;
  }
}

function article(type: FlagType): string {
  return type === "integer" || type === "object" ? "an" : "a";
}
