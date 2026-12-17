import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, test } from "vitest";

// The CloudFront Function in front of the web app's pages (ADR 0009, ADR
// 0019). CloudFront runs the file as it is, so it has no exports; Terraform
// renders the expected Authorization header into it, as this does.
const file = resolve(import.meta.dirname, "../../../deploy/terraform/modules/static-site/viewer-request.js");

type Answer = { uri?: string; statusCode?: number; headers?: Record<string, { value: string }> };

const load = (expectedAuthorization: string) => {
  const code = readFileSync(file, "utf8").replace("${expected_authorization}", expectedAuthorization);
  return new Function(`${code}; return handler;`)() as (event: unknown) => Answer;
};

const request = (uri: string, authorization?: string) => ({
  request: { uri, headers: authorization ? { authorization: { value: authorization } } : {} },
});

const basic = `Basic ${btoa("togglenest:a-long-dev-password")}`;

describe("without a password", () => {
  const handler = load("");

  test.each([
    ["/", "/index.html"],
    ["/projects/123", "/index.html"],
    ["/assets/index-abc.js", "/assets/index-abc.js"],
    ["/favicon.svg", "/favicon.svg"],
  ])("%s gets %s", (uri, expected) => {
    expect(handler(request(uri)).uri).toBe(expected);
  });
});

describe("with a password", () => {
  const handler = load(basic);

  test.each([
    ["none", undefined],
    ["the wrong one", `Basic ${btoa("togglenest:wrong")}`],
    ["a bearer token", "Bearer abc"],
  ])("asks for it when given %s", (_, authorization) => {
    const answer = handler(request("/projects/123", authorization));
    expect(answer.statusCode).toBe(401);
    expect(answer.headers?.["www-authenticate"]?.value).toContain("Basic");
    expect(answer.headers?.["cache-control"]?.value).toBe("no-store");
  });

  test.each([
    ["/projects/123", "/index.html"],
    ["/assets/index-abc.js", "/assets/index-abc.js"],
  ])("lets %s through with it", (uri, expected) => {
    expect(handler(request(uri, basic)).uri).toBe(expected);
  });
});
