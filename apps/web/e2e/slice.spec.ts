import { expect, test } from "@playwright/test";
import { signInAsNewUser, signInAsOps } from "./signIn";

// The whole first slice, through the real stack: an operator makes an invite
// code; someone joins with it, makes a project and a flag, turns it on in
// production, makes an SDK key, and evaluates the flag over OFREP as an
// OpenFeature provider would (ADR 0001).
test("from invite code to evaluating a flag", async ({ page, browser }) => {
  // Ops joins (once: later runs find them joined) and makes a code.
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join" });
  const admin = page.getByRole("link", { name: "Admin console" });
  // isVisible doesn't wait, so wait for whichever page it is first.
  await expect(join.or(admin)).toBeVisible();
  if (await join.isVisible()) await join.click();
  await admin.click();
  await page.getByRole("navigation", { name: "Admin console" }).getByRole("link", { name: "Invite codes" }).click();
  await page.getByLabel("Note", { exact: true }).fill("e2e");
  await page.getByRole("button", { name: "Make codes" }).click();
  const code = (await page.getByRole("status").locator("code").textContent()) ?? "";
  expect(code).toMatch(/^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$/);

  // Someone new joins with it.
  const context = await browser.newContext();
  const sam = await context.newPage();
  await signInAsNewUser(sam, "Sam E2E");
  await sam.getByLabel("Invite code").fill(code);
  await sam.getByRole("button", { name: "Join" }).click();
  await expect(sam.getByRole("heading", { name: "Sam E2E" })).toBeVisible();

  // A project and a flag, turned on in production.
  await sam.getByLabel("Project name").fill("Web shop");
  await sam.getByRole("button", { name: "Create project" }).click();
  await expect(sam.getByRole("heading", { name: "Web shop" })).toBeVisible();
  await sam.getByRole("button", { name: "New flag" }).click();
  await sam.getByLabel("Key").fill("new-checkout");
  await sam.getByRole("button", { name: "Create flag" }).click();
  const prod = sam.getByRole("switch", { name: "new-checkout in Production" });
  await expect(prod).not.toBeChecked();
  await prod.click();
  await expect(prod).toBeChecked();

  // An SDK key for production.
  await sam.getByRole("tab", { name: "SDK keys" }).click();
  await sam.getByLabel("Key name").fill("Web app");
  await sam.getByRole("button", { name: "Environment" }).click();
  await sam.getByRole("option", { name: "Production" }).click();
  await sam.getByRole("button", { name: "Create key" }).click();
  const secret = (await sam.getByRole("status").locator("code").textContent()) ?? "";
  expect(secret).toMatch(/^tn_/);

  // Evaluate it as an OFREP provider: no sign-in, just the key.
  const res = await page.request.post("http://localhost:8180/api/flags/ofrep/v1/evaluate/flags/new-checkout", {
    headers: { "X-API-Key": secret },
    data: { context: { targetingKey: "user-1" } },
  });
  expect(res.status()).toBe(200);
  expect(await res.json()).toMatchObject({ key: "new-checkout", value: true, variant: "on", reason: "STATIC" });

  const unknown = await page.request.post("http://localhost:8180/api/flags/ofrep/v1/evaluate/flags/nothing", {
    headers: { "X-API-Key": secret },
    data: { context: {} },
  });
  expect(unknown.status()).toBe(404);
  await context.close();
});
