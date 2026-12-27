import { expect, test } from "@playwright/test";
import { signInAsNewUser, signInAsOps } from "./signIn";

// An operator limits an organisation, whose owner is then told so, and lifts
// it again (ADR 0032).
test("an operator limits an organisation's projects", async ({ page, browser }) => {
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  await expect(join.or(page.getByRole("link", { name: "Admin console" }))).toBeVisible();
  if (await join.isVisible()) await join.click();
  await expect(page.getByRole("link", { name: "Admin console" })).toBeVisible();
  await page.goto("/admin/invite-codes");
  await page.getByRole("button", { name: "Make codes" }).click();
  const code = (await page.getByRole("status").locator("code").textContent()) ?? "";

  const context = await browser.newContext();
  const sam = await context.newPage();
  const name = `Sam ${Date.now()}`;
  const sub = await signInAsNewUser(sam, name);
  await sam.getByLabel("Invite code").fill(code);
  await sam.getByRole("button", { name: "Join", exact: true }).click();
  await sam.getByLabel("Project name").fill("First");
  await sam.getByRole("button", { name: "Create project" }).click();
  await expect(sam.getByRole("heading", { name: "First" })).toBeVisible();

  await page.goto(`/admin/people/account?id=${sub}`);
  await page.getByRole("main").getByRole("link", { name }).click();
  const limits = page.getByRole("region", { name: "Limits" });
  await limits.getByRole("button", { name: "Change the limits" }).click();
  await limits.getByLabel("Projects").fill("1");
  await limits.getByLabel("Reason").fill("Trying it");
  await limits.getByRole("button", { name: "Save the limits" }).click();
  await expect(limits.getByText(/its own, instead of/)).toBeVisible();

  await sam.goto("/");
  await sam.getByLabel("Project name").fill("Second");
  await sam.getByRole("button", { name: "Create project" }).click();
  await expect(sam.getByText(/An organisation can have up to 1 project/)).toBeVisible();

  await limits.getByRole("button", { name: "Change the limits" }).click();
  await limits.getByLabel("Projects").fill("");
  await limits.getByLabel("Reason").fill("Done");
  await limits.getByRole("button", { name: "Save the limits" }).click();
  await expect(limits.getByRole("button", { name: "Change the limits" })).toBeVisible();
  await expect(limits.getByText(/its own, instead of/)).toBeHidden();
  await sam.getByRole("button", { name: "Create project" }).click();
  await expect(sam.getByRole("heading", { name: "Second" })).toBeVisible();
  await context.close();
});
