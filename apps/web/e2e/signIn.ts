import { expect, type Page } from "@playwright/test";
import { randomUUID } from "node:crypto";

/** Signs in to mock-oidc as a new person, who hasn't joined yet. */
export async function signInAsNewUser(page: Page, name = "E2E User") {
  const sub = `e2e-${randomUUID()}`;
  await page.goto("/");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL(/localhost:8190/);
  // Open "Someone else" directly: clicking its summary races the page load.
  await page.locator("details").evaluate((d) => ((d as HTMLDetailsElement).open = true));
  await page.getByLabel("Username", { exact: true }).fill("e2e");
  await page.getByLabel(/Claims/).fill(JSON.stringify({ sub, name }));
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Join the nest" })).toBeVisible();
  return sub;
}

/** Signs in as Ops, the local stack's operator (IDENTITY_OPERATORS). */
export async function signInAsOps(page: Page) {
  await page.goto("/");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL(/localhost:8190/);
  await page.getByRole("button", { name: /Ops, the operator/ }).click();
}
