import { screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { useAuth } from "react-oidc-context";
import { beforeEach, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

function openConsole() {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  server.use(...api.handlers());
  return () => renderApp("/admin");
}

it("shows versions, health, settings and links", async () => {
  const open = openConsole();
  server.use(
    http.get("*/api/identity/operator/deployment", () =>
      HttpResponse.json({
        service: { version: "v1.2.0", commit: "0123456789abcdef", telemetry: true, databaseReachable: true },
        environment: "prod",
        sdkUrl: "https://api.example.com/flags",
        signUp: "open",
        maxMembers: 6,
        links: [{ name: "Alarms", url: "https://example.com/alarms" }],
      }),
    ),
    http.get("*/api/flags/operator/deployment", () =>
      HttpResponse.json({
        service: { version: "v1.2.0", telemetry: false, databaseReachable: false },
        limits: { projects: 10, flags: 200, sdkKeys: 10, requestsPerSecond: 5 },
      }),
    ),
  );
  open();
  const about = await screen.findByRole("region", { name: "About this deployment" });
  expect(await within(about).findByRole("row", { name: "identity Well v1.2.0 (0123456) Sent" })).toBeInTheDocument();
  expect(
    await within(about).findByRole("row", { name: "flags Can't reach its database v1.2.0 Not sent" }),
  ).toBeInTheDocument();
  expect(about).toHaveTextContent("Environmentprod");
  expect(about).toHaveTextContent("Open to anyone");
  expect(about).toHaveTextContent("https://api.example.com/flags");
  expect(about).toHaveTextContent("10 projects, 200 flags a project, 10 SDK keys a project, 5 requests a second");
  const link = within(about).getByRole("link", { name: /Alarms/ });
  expect(link).toHaveAttribute("target", "_blank");
  expect(link).toHaveAttribute("rel", "noopener noreferrer");
});

it("says when a service isn't answering, and has no links by default", async () => {
  const open = openConsole();
  server.use(http.get("*/api/flags/operator/deployment", () => new HttpResponse(null, { status: 503 })));
  open();
  const about = await screen.findByRole("region", { name: "About this deployment" });
  expect(await within(about).findByRole("row", { name: "flags Not answering" })).toBeInTheDocument();
  expect(await within(about).findByRole("row", { name: "identity Well development Not sent" })).toBeInTheDocument();
  expect(within(about).queryByRole("link")).not.toBeInTheDocument();
});
