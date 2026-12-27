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
  await page.getByRole("button", { name: "Make codes" }).click();
  const code = (await page.getByRole("status").locator("code").textContent()) ?? "";

  // A code that got out is stopped.
  await page.getByRole("button", { name: `Revoke ${code}` }).click();
  await page.getByLabel("Reason").fill("Posted in public");
  await page.getByRole("button", { name: "Revoke it" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: code }).filter({ hasText: /Revoked \d/ })).toBeVisible();

  await console.getByRole("link", { name: "Record" }).click();
  await expect(page.getByRole("row").filter({ hasText: code }).filter({ hasText: "Posted in public" })).toContainText("Revoked an invite code");
  await expect(page.getByRole("row").filter({ hasText: code }).last()).toContainText("Made an invite code");
});

test("nobody else can open the console, or downloads it", async ({ page }) => {
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  await expect(join.or(page.getByRole("link", { name: "Admin console" }))).toBeVisible();
  if (await join.isVisible()) await join.click();
  await page.getByRole("link", { name: "Admin console" }).click();
  // Both services answer and reach their databases (ADR 0034).
  const about = page.getByRole("region", { name: "About this deployment" });
  await expect(about.getByRole("row", { name: /^identity Well/ })).toBeVisible();
  await expect(about.getByRole("row", { name: /^flags Well/ })).toBeVisible();
  await page.getByRole("navigation", { name: "Admin console" }).getByRole("link", { name: "Invite codes" }).click();
  await page.getByRole("button", { name: "Make codes" }).click();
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

test("an operator finds an account, and gives its team a new owner", async ({ page, browser }) => {
  // Sam joins, makes a project, and invites Alex.
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  await expect(join.or(page.getByRole("link", { name: "Admin console" }))).toBeVisible();
  if (await join.isVisible()) await join.click();
  await page.getByRole("link", { name: "Admin console" }).click();
  const console = page.getByRole("navigation", { name: "Admin console" });
  await console.getByRole("link", { name: "Invite codes" }).click();
  const stamp = Date.now();
  await page.getByLabel("Note", { exact: true }).fill(`beta ${stamp}`);
  await page.getByLabel("How many").fill("2");
  await page.getByRole("button", { name: "Make codes" }).click();
  await expect(page.getByRole("status")).toContainText("2 new codes");
  const code = (await page.getByRole("status").locator("code").first().textContent()) ?? "";

  const samsContext = await browser.newContext();
  const sam = await samsContext.newPage();
  await signInAsNewUser(sam, `Sam ${stamp}`);
  await sam.getByLabel("Invite code").fill(code);
  await sam.getByRole("button", { name: "Join", exact: true }).click();
  await sam.getByLabel("Project name").fill("Web shop");
  await sam.getByRole("button", { name: "Create project" }).click();
  await sam.getByRole("button", { name: "New flag" }).click();
  await sam.getByLabel("Key").fill("new-checkout");
  await sam.getByRole("button", { name: "Create flag" }).click();
  await expect(sam.getByRole("switch", { name: "new-checkout in Production" })).toBeVisible();
  await sam.goto("/");
  await sam.getByRole("link", { name: "People" }).click();
  await sam.getByRole("button", { name: "Make an invite" }).click();
  const invite = (await sam.getByRole("status").locator("code").textContent()) ?? "";
  const alexsContext = await browser.newContext();
  const alex = await alexsContext.newPage();
  await signInAsNewUser(alex, `Alex ${stamp}`);
  await alex.getByLabel("Invite code").fill(invite);
  await alex.getByRole("button", { name: "Join", exact: true }).click();
  await expect(alex.getByRole("link", { name: /Web shop/ })).toBeVisible();

  // Ops finds Sam, their organisation, and what's in it.
  await console.getByRole("link", { name: "People" }).click();
  await page.getByLabel("Start of a name, or an ID").fill(`sam ${stamp}`);
  await page.getByRole("button", { name: "Search" }).click();
  await page.getByRole("link", { name: `Sam ${stamp}` }).click();
  await expect(page.getByText(code)).toBeVisible();
  await page.getByRole("main").getByRole("link", { name: /^Sam / }).click();
  await page.getByRole("button", { name: "Web shop" }).click();
  await expect(page.getByText("new-checkout")).toBeVisible();
  await expect(page.getByText(/off everywhere/)).toBeVisible();

  // Sam's code led to a project, but no SDK key.
  await console.getByRole("link", { name: "Invite codes" }).click();
  await page.getByLabel("Start of the note").fill(`beta ${stamp}`);
  await page.getByRole("button", { name: "Filter" }).click();
  await expect(page.getByLabel("Who joined")).toHaveText("Codes made2Joined1Made a project1Made an SDK key0Used it in an app0");
  await page.getByLabel("State").selectOption("Used");
  await page.getByRole("link", { name: `Sam ${stamp}` }).click();
  await page.getByRole("main").getByRole("link", { name: /^Sam / }).click();

  // Alex becomes an owner, and can see why they are.
  await page.getByRole("button", { name: `Make Alex ${stamp} an owner` }).click();
  await page.getByLabel("Reason").fill("Sam lost their phone");
  await page.getByRole("button", { name: `Make Alex ${stamp} an owner` }).click();
  await expect(page.getByRole("list", { name: "Members" }).getByText(/^Owner/)).toHaveCount(2);
  await console.getByRole("link", { name: "Record" }).click();
  await expect(page.getByRole("row").filter({ hasText: "Sam lost their phone" }).first()).toContainText("Made a member an owner");

  await alex.reload();
  await alex.getByRole("link", { name: "People" }).first().click();
  await expect(alex.getByText(/made an owner by Togglenest's operators/)).toBeVisible();
  await samsContext.close();
  await alexsContext.close();
});
