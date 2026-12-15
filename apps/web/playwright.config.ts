import { defineConfig, devices } from "@playwright/test";

// End-to-end tests (ADR 0011): the real web app against the Docker Compose
// stack (gateway, identity and flags services, MongoDB, mock-oidc), as CI
// runs them. Start the stack first: `task up:all`.
export default defineConfig({
  testDir: "e2e",
  workers: 1,
  timeout: 120_000,
  expect: { timeout: 30_000 },
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: "http://localhost:5180",
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "pnpm dev",
    url: "http://localhost:5180",
    reuseExistingServer: !process.env.CI,
  },
});
