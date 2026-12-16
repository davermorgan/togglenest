import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test } from "vitest";

// The CloudFront Function in front of the site (ADR 0017). CloudFront runs
// the file as it is, so it has no exports.
const file = resolve(import.meta.dirname, "../../../deploy/terraform/site/viewer-request.js");
const handler = new Function(`${readFileSync(file, "utf8")}; return handler;`)();

const ask = (host: string, uri: string) => {
  const answer = handler({ request: { uri, headers: { host: { value: host } } } });
  return answer.statusCode ? `${answer.statusCode} ${answer.headers.location.value}` : answer.uri;
};

test.each([
  ["togglenest.com", "/", "/index.html"],
  ["togglenest.com", "/faqs/", "/faqs/index.html"],
  ["togglenest.com", "/favicon.svg", "/favicon.svg"],
  ["togglenest.com", "/faqs", "301 https://togglenest.com/faqs/"],
  ["www.togglenest.com", "/", "301 https://togglenest.com/"],
  ["www.togglenest.com", "/faqs", "301 https://togglenest.com/faqs/"],
  ["togglenest.com", "//example.com", "//example.com"],
  ["togglenest.com", "//example", "301 https://togglenest.com//example/"],
])("%s%s", (host, uri, expected) => {
  expect(ask(host, uri)).toBe(expected);
});
