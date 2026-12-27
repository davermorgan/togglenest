import { expect, test } from "@playwright/test";
import { signInAsOps } from "./signIn";

// Someone reports a leaked SDK key (ADR 0029). Ops is the owner too, as an
// operator can have projects of their own.
test("an operator finds a leaked key from its secret, and revokes it", async ({ page }) => {
  const project = `Leaky ${Date.now()}`;
  await signInAsOps(page);
  const join = page.getByRole("button", { name: "Join", exact: true });
  await expect(join.or(page.getByRole("link", { name: "Admin console" }))).toBeVisible();
  if (await join.isVisible()) await join.click();
  await page.getByLabel("Project name").fill(project);
  await page.getByRole("button", { name: "Create project" }).click();
  await page.getByRole("tab", { name: "SDK keys" }).click();
  await page.getByLabel("Key name").fill("Web app");
  await page.getByRole("button", { name: "Create key" }).click();
  const secret = (await page.getByRole("status").locator("code").textContent()) ?? "";
  const projectPage = page.url();
  const evaluate = () =>
    page.request.post("/api/flags/ofrep/v1/evaluate/flags", { headers: { "X-API-Key": secret }, data: { context: {} } });
  expect((await evaluate()).status()).toBe(200);

  await page.goto("/admin/sdk-keys");
  await page.getByLabel("Secret").fill(secret);
  await page.getByRole("button", { name: "Find it" }).click();
  const key = page.getByRole("region", { name: "The key" });
  await expect(key).toContainText(project);
  expect(page.url()).not.toContain(secret);
  await key.getByLabel("Reason").fill("Found in a public repository.");
  await key.getByRole("button", { name: "Revoke this key" }).click();
  await expect(key.getByRole("status")).toContainText("Found in a public repository.");
  expect((await evaluate()).status()).toBe(401);

  await page.getByRole("navigation", { name: "Admin console" }).getByRole("link", { name: "Record" }).click();
  await page
    .getByRole("navigation", { name: "Record of" })
    .getByRole("link", { name: "Projects, SDK keys and limits" })
    .click();
  await expect(page.getByRole("row").nth(1)).toContainText("Revoked an SDK key");

  // Its owner sees why, and clears it away.
  await page.goto(projectPage);
  await page.getByRole("tab", { name: "SDK keys" }).click();
  await expect(page.getByText(/Revoked by Togglenest's operators/)).toBeVisible();
  await page.getByRole("button", { name: "Remove Web app" }).click();
  await expect(page.getByText("No SDK keys yet.")).toBeVisible();
});
