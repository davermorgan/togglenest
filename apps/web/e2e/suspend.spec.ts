import { expect, test } from "@playwright/test";
import { signInAsNewUser, signInAsOps } from "./signIn";

// Suspending an organisation, then an account, then removing the account and
// all it had (ADR 0030), through the real stack: identity and flags each do
// their part.
test("an operator suspends and removes an account and its organisation", async ({ page, browser }) => {
  const name = `Sam ${Date.now()}`;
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
  const sub = await signInAsNewUser(sam, name);
  await sam.getByLabel("Invite code").fill(code);
  await sam.getByRole("button", { name: "Join", exact: true }).click();
  await sam.getByLabel("Project name").fill("Web shop");
  await sam.getByRole("button", { name: "Create project" }).click();
  await sam.getByRole("tab", { name: "SDK keys" }).click();
  await sam.getByLabel("Key name").fill("Web app");
  await sam.getByRole("button", { name: "Create key" }).click();
  const secret = (await sam.getByRole("status").locator("code").textContent()) ?? "";
  const evaluate = async () =>
    (
      await page.request.post("/api/flags/ofrep/v1/evaluate/flags", {
        headers: { "X-API-Key": secret },
        data: { context: {} },
      })
    ).status();

  // The organisation: Sam can't change it, but their apps carry on.
  await page.goto(`/admin/people/account?id=${sub}`);
  await page.getByRole("main").getByRole("link", { name }).click();
  const standing = page.getByRole("region", { name: "Standing" });
  const suspend = async (reason: string) => {
    await standing.getByRole("button", { name: "Suspend" }).click();
    await standing.getByLabel("Reason").fill(reason);
    await standing.getByRole("button", { name: "Suspend" }).click();
    await expect(standing.getByRole("status")).toContainText(reason);
  };
  await suspend("Unpaid");
  await sam.reload();
  await expect(sam.getByText(/The reason given: Unpaid/)).toBeVisible();
  await sam.getByRole("tab", { name: "SDK keys" }).click();
  await sam.getByLabel("Key name").fill("Another");
  await sam.getByRole("button", { name: "Create key" }).click();
  await expect(sam.getByText(/The organisation is suspended/)).toBeVisible();
  expect(await evaluate()).toBe(200);
  await standing.getByRole("button", { name: "Lift the suspension" }).click();
  await standing.getByLabel("Reason").fill("Paid");
  await standing.getByRole("button", { name: "Lift" }).click();
  await expect(standing.getByRole("status")).toContainText("good standing");
  await sam.getByRole("button", { name: "Create key" }).click();
  await expect(sam.getByText("Another")).toBeVisible();

  // The account: Sam sees only why.
  await page.goto(`/admin/people/account?id=${sub}`);
  await suspend("Spamming");
  await sam.reload();
  await expect(sam.getByRole("heading", { name: "Your account is suspended" })).toBeVisible();
  await expect(sam.getByText(/Spamming/)).toBeVisible();
  expect(await evaluate()).toBe(200);

  // Removed, with the organisation only Sam was in.
  await standing.getByRole("button", { name: "Remove" }).click();
  await standing.getByLabel("Reason").fill("Asked to go");
  await standing.getByLabel(/to confirm/).fill(name);
  await standing.getByRole("button", { name: "Remove for good" }).click();
  await expect(page.getByRole("heading", { name: "People" })).toBeVisible();
  expect(await evaluate()).toBe(401);
  await sam.goto("/");
  await expect(sam.getByRole("heading", { name: "Join the nest" })).toBeVisible();
  await page.goto("/admin/record");
  await expect(
    page.getByRole("row").filter({ hasText: "Asked to go" }).filter({ hasText: "Removed an account" }).first(),
  ).toBeVisible();
  await context.close();
});
