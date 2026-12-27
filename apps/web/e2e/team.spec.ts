import { expect, test } from "@playwright/test";
import { signInAsNewUser, signInAsOps } from "./signIn";

// Inviting a teammate (ADR 0028), through the real stack: an owner makes a
// team invite; someone new joins Togglenest with it, landing in the team, and
// can see its projects until they leave.
test("invite a teammate, who joins and leaves", async ({ page, browser }) => {
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  const people = page.getByRole("link", { name: "People" });
  await expect(join.or(people)).toBeVisible();
  if (await join.isVisible()) await join.click();

  const project = `Shared ${Date.now()}`;
  await page.getByLabel("Project name").fill(project);
  await page.getByRole("button", { name: "Create project" }).click();
  await expect(page.getByRole("heading", { name: project })).toBeVisible();
  await page.goto("/");

  await people.click();
  await page.getByLabel("Who it's for").fill("Alex");
  await page.getByRole("button", { name: "Make an invite" }).click();
  const code = (await page.getByRole("status").locator("code").textContent()) ?? "";
  expect(code).toMatch(/^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$/);

  // Alex isn't an operator and has no other invite code.
  const context = await browser.newContext();
  const alex = await context.newPage();
  const name = `Alex ${Date.now()}`;
  await signInAsNewUser(alex, name);
  await alex.getByLabel("Invite code").fill(code);
  await alex.getByRole("button", { name: "Join", exact: true }).click();
  await alex.getByRole("link", { name: new RegExp(project) }).click();
  await expect(alex.getByRole("heading", { name: project })).toBeVisible();
  const projectUrl = alex.url();

  await alex.goto("/");
  await alex.getByRole("link", { name: "People" }).click();
  await expect(alex.getByText("(you)")).toBeVisible();
  await expect(alex.getByRole("button", { name: "Make an invite" })).toHaveCount(0);
  alex.on("dialog", (d) => void d.accept());
  await alex.getByRole("button", { name: "Leave" }).click();

  // Their own organisation is left, and the team's project is out of reach.
  await expect(alex.getByRole("heading", { name })).toBeVisible();
  await alex.goto(projectUrl);
  await expect(alex.getByText(/isn't yours to see/)).toBeVisible();
  await context.close();
});
