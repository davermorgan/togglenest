import { expect, test } from "@playwright/test";
import { signInAsNewUser, signInAsOps } from "./signIn";

// An operator posts a notice, someone else sees and dismisses it, and it's
// ended (ADR 0033).
test("an operator posts a notice", async ({ page, browser }) => {
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  await expect(join.or(page.getByRole("link", { name: "Admin console" }))).toBeVisible();
  if (await join.isVisible()) await join.click();
  await expect(page.getByRole("link", { name: "Admin console" })).toBeVisible();

  const text = `Down for ten minutes at ${Date.now()}`;
  await page.goto("/admin/notices");
  await page.getByLabel("Message").fill(`${text}. See [the status page](https://example.com/status).`);
  await page.getByLabel("Kind").selectOption("warning");
  await expect(page.getByRole("group", { name: "Preview" })).toContainText(text);
  await page.getByRole("button", { name: "Post it" }).click();
  const posted = page.getByRole("list", { name: "Posted notices" }).getByRole("listitem").filter({ hasText: text });
  await expect(posted).toContainText("Showing now");

  const context = await browser.newContext();
  const sam = await context.newPage();
  await signInAsNewUser(sam, `Sam ${Date.now()}`);
  const notice = sam.getByRole("region", { name: "Notices" }).getByRole("alert").filter({ hasText: text });
  await expect(notice.getByRole("link", { name: "the status page" })).toHaveAttribute("href", "https://example.com/status");
  const saved = sam.waitForResponse((r) => r.url().endsWith("/dismiss") && r.ok());
  await notice.getByRole("button", { name: "Dismiss" }).click();
  await saved;
  await expect(notice).toBeHidden();
  const asked = sam.waitForResponse((r) => r.url().endsWith("/identity/notices"));
  await sam.reload();
  await asked;
  await expect(sam.getByLabel("Invite code")).toBeVisible();
  await expect(notice).toBeHidden();
  await context.close();

  await posted.getByRole("button", { name: "End it now" }).click();
  await expect(posted).toContainText("Ended");
  await expect(page.getByRole("region", { name: "Notices" }).filter({ hasText: text })).toBeHidden();
});
