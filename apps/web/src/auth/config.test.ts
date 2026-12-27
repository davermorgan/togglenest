import type { User } from "oidc-client-ts";
import { describe, expect, it } from "vitest";
import { returnPath } from "./config";

const user = (state: unknown) => ({ state }) as User;

describe("returnPath", () => {
  it("is the page sign-in started from", () => {
    expect(returnPath(user({ returnTo: "/admin/record" }))).toBe("/admin/record");
  });

  it("is nothing if it wasn't given, or leaves the site", () => {
    for (const state of [undefined, null, "x", {}, { returnTo: 1 }, { returnTo: "https://evil.example" }, { returnTo: "//evil.example" }, { returnTo: "/\\evil.example" }])
      expect(returnPath(user(state))).toBeUndefined();
    expect(returnPath(undefined)).toBeUndefined();
  });
});
