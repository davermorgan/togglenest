import { JSDOM } from "jsdom";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, posix, relative, resolve, sep } from "node:path";
import { describe, expect, test } from "vitest";

// Checks the built site (pnpm test builds it first): every page has what
// search engines and screen readers need, and no link inside it is broken.
const dist = resolve(import.meta.dirname, "../dist");
const pages = readdirSync(dist, { recursive: true, encoding: "utf8" })
  .filter((f) => f.endsWith(".html"))
  .map((f) => {
    const file = relative(dist, join(dist, f)).split(sep).join("/");
    const document = new JSDOM(readFileSync(join(dist, f), "utf8")).window.document;
    return { path: `/${file.replace(/index\.html$/, "")}`, document };
  });
const page = (path: string) => pages.find((p) => p.path === path)?.document;

test("has the pages it should", () => {
  expect(pages.map((p) => p.path).sort()).toEqual(["/", "/404.html", "/docs/getting-started/", "/faqs/", "/privacy/", "/terms/"]);
});

describe.each(pages)("$path", ({ path, document }) => {
  test("has a title, a description and one main heading", () => {
    expect(document.title).toContain("Togglenest");
    expect(document.querySelector("meta[name=description]")?.getAttribute("content")).toBeTruthy();
    expect(document.querySelectorAll("h1")).toHaveLength(1);
    expect(document.documentElement.lang).toBe("en-GB");
  });

  test("has no broken links to this site", () => {
    const broken = [...document.querySelectorAll("a[href]")]
      .map((a) => a.getAttribute("href") ?? "")
      .filter((href) => !/^[a-z]+:/.test(href))
      .filter((href) => {
        const [target = "", hash] = href.split("#");
        const to = target === "" ? path : posix.resolve("/", target) + (target.endsWith("/") && target !== "/" ? "/" : "");
        const found = page(to);
        if (!found) return !existsSync(join(dist, to)) || target.endsWith("/");
        return hash ? !found.getElementById(hash) : false;
      });
    expect(broken).toEqual([]);
  });

  test("has no missing images", () => {
    const missing = [...document.querySelectorAll("img[src], link[rel~=icon], link[rel=apple-touch-icon]")]
      .map((e) => e.getAttribute("src") ?? e.getAttribute("href") ?? "")
      .concat(new URL(document.querySelector("meta[property='og:image']")?.getAttribute("content") ?? "").pathname)
      .filter((src) => !existsSync(join(dist, src)));
    expect(missing).toEqual([]);
  });
});

test("the flag demo has a labelled switch for each environment", () => {
  const labels = [...(page("/")?.querySelectorAll<HTMLInputElement>("input[role=switch]") ?? [])].map(
    (i) => [i.labels?.[0]?.textContent, i.checked],
  );
  expect(labels).toEqual([
    ["Development", true],
    ["Production", false],
  ]);
});
