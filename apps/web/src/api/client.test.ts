import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { server } from "../test/setup";
import { accessToken, apiFetch, ApiError } from "./client";
import { oidcAuthority, oidcClientId } from "../auth/config";

describe("apiFetch", () => {
  it("sends the access token and query, and returns the body", async () => {
    window.sessionStorage.setItem(
      `oidc.user:${oidcAuthority}:${oidcClientId}`,
      JSON.stringify({ access_token: "tok", token_type: "Bearer", profile: {}, expires_at: Date.now() / 1000 + 600 }),
    );
    let seen: Request | undefined;
    server.use(
      http.post("*/api/x", ({ request }) => {
        seen = request;
        return HttpResponse.json({ ok: true });
      }),
    );
    const body = await apiFetch<{ ok: boolean }>({
      url: "/api/x",
      method: "POST",
      params: { a: 1, b: undefined, c: ["x", "y"] },
      data: { n: 1 },
    });
    expect(body).toEqual({ ok: true });
    expect(seen?.headers.get("Authorization")).toBe("Bearer tok");
    expect(new URL(seen!.url).search).toBe("?a=1&c=x&c=y");
  });

  it("sends no token when signed out or expired", async () => {
    expect(accessToken()).toBeUndefined();
    window.sessionStorage.setItem(
      `oidc.user:${oidcAuthority}:${oidcClientId}`,
      JSON.stringify({ access_token: "old", token_type: "Bearer", profile: {}, expires_at: 1 }),
    );
    expect(accessToken()).toBeUndefined();
  });

  it("throws ApiError with the problem", async () => {
    server.use(
      http.get("*/api/x", () =>
        HttpResponse.json({ title: "Conflict", status: 409, code: "version_conflict" }, { status: 409 }),
      ),
    );
    const err = await apiFetch({ url: "/api/x", method: "GET" }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).code).toBe("version_conflict");
  });

  it("copes with errors that aren't problems", async () => {
    server.use(http.get("*/api/x", () => new HttpResponse(null, { status: 503 })));
    const err = (await apiFetch({ url: "/api/x", method: "GET" }).catch((e: unknown) => e)) as ApiError;
    expect(err.message).toBe("Request failed (503)");
    expect(err.code).toBeUndefined();
  });
});
