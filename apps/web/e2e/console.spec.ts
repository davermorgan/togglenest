import { expect, test } from "@playwright/test";
import { signInAsNewUser, signInAsOps } from "./signIn";

// Opening the admin console (ADR 0029), through the real stack: the local
// deployment wants an acr of "mfa" from operators.
test("an operator opens the console after signing in more strongly", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", { name: /Ops, without a second step/ }).click();
  const join = page.getByRole("button", { name: "Join", exact: true });
  const admin = page.getByRole("link", { name: "Admin console" });
  await expect(join.or(admin)).toBeVisible();
  if (await join.isVisible()) await join.click();
  await expect(admin).toBeVisible();

  await page.goto("/admin/record");
  await page.getByRole("button", { name: "Sign in again" }).click();
  await page.waitForURL(/localhost:8190.*acr_values=mfa/);
  await page.getByRole("button", { name: /Ops, the operator/ }).click();
  // Back where they were.
  await expect(page.getByRole("heading", { name: "Record" })).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/admin/record");

  // What they do is recorded.
  const console = page.getByRole("navigation", { name: "Admin console" });
  await console.getByRole("link", { name: "Invite codes" }).click();
  await page.getByRole("button", { name: "Make a code" }).click();
  const code = (await page.getByRole("status").locator("code").textContent()) ?? "";
  await console.getByRole("link", { name: "Record" }).click();
  await expect(page.getByRole("row", { name: new RegExp(`Ops.*Made an invite code.*${code}`) })).toBeVisible();
});

test("nobody else can open the console, or downloads it", async ({ page }) => {
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  await expect(join.or(page.getByRole("link", { name: "Admin console" }))).toBeVisible();
  if (await join.isVisible()) await join.click();
  await page.getByRole("link", { name: "Admin console" }).click();
  await page.getByRole("navigation", { name: "Admin console" }).getByRole("link", { name: "Invite codes" }).click();
  await page.getByRole("button", { name: "Make a code" }).click();
  const code = (await page.getByRole("status").locator("code").textContent()) ?? "";
  await page.getByRole("button", { name: "Log out" }).click();

  await signInAsNewUser(page, "Sam E2E");
  await page.getByLabel("Invite code").fill(code);
  await page.getByRole("button", { name: "Join", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sam E2E" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Admin console" })).toHaveCount(0);

  const downloaded: string[] = [];
  page.on("request", (r) => downloaded.push(new URL(r.url()).pathname));
  await page.goto("/admin");
  await expect(page.getByText(/for the people who run this Togglenest/)).toBeVisible();
  expect(downloaded.filter((p) => /\/admin\/|Console/.test(p))).toEqual([]);
});
