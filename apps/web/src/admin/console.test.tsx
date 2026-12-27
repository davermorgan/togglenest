import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

const signinRedirect = vi.fn(() => Promise.resolve());

beforeEach(() => {
  signinRedirect.mockClear();
  vi.mocked(useAuth).mockReturnValue({ ...signedIn, signinRedirect } as unknown as ReturnType<typeof useAuth>);
});

function operator(): FakeApi {
  const api = new FakeApi();
  api.operator = true;
  return api.joined("Ops");
}

describe("the admin console", () => {
  it("opens for operators, from the main menu", async () => {
    server.use(...operator().handlers());
    renderApp("/");
    await userEvent.click(await screen.findByRole("link", { name: "Admin console" }));
    expect(await screen.findByRole("heading", { name: "Admin console" })).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Invite codes" })).toHaveLength(2);
    expect(await screen.findByText("Takes an invite code")).toBeInTheDocument();
    expect(screen.getByText("Up to 6")).toBeInTheDocument();
  });

  it("isn't linked or opened for anyone else", async () => {
    server.use(...new FakeApi().joined().handlers());
    renderApp("/admin/record");
    expect(await screen.findByText(/for the people who run this Togglenest/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Admin console" })).not.toBeInTheDocument();
  });

  it("sends an operator who hasn't joined to join", async () => {
    const api = new FakeApi();
    api.operator = true;
    server.use(...api.handlers());
    const { router } = renderApp("/admin");
    expect(await screen.findByRole("heading", { name: "Join the nest" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
  });

  it("keeps the old address of invite codes working", async () => {
    server.use(...operator().handlers());
    const { router } = renderApp("/invite-codes");
    expect(await screen.findByRole("heading", { name: "Invite codes" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/admin/invite-codes");
  });

  it("asks for a stronger sign-in, and comes back to the same page", async () => {
    const api = operator();
    api.stepUp = "mfa passkey";
    server.use(...api.handlers());
    renderApp("/admin/record");
    await userEvent.click(await screen.findByRole("button", { name: "Sign in again" }));
    expect(signinRedirect).toHaveBeenCalledWith({ acr_values: "mfa passkey", state: { returnTo: "/admin/record" } });
  });

  it("says when it can't be opened, or a page isn't there", async () => {
    server.use(
      http.get("*/api/identity/operator", () => HttpResponse.json({ message: "Service Unavailable" }, { status: 503 }), { once: true }),
      ...operator().handlers(),
    );
    const first = renderApp("/admin");
    expect(await screen.findByRole("alert")).toHaveTextContent("Couldn't open the admin console");
    first.unmount();
    renderApp("/admin/nowhere");
    expect(await screen.findByRole("navigation", { name: "Admin console" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Admin console" })).not.toBeInTheDocument();
  });
});

describe("the record", () => {
  it("lists what operators did, a page at a time", async () => {
    const api = operator();
    api.actions = [1, 2, 3].map((n) => ({
      id: `01940000-0000-7000-8000-00000000040${n}`,
      action: n === 3 ? "something_new" : "invite_code_created",
      operator: n === 3 ? { id: "gone" } : { id: "ops", displayName: "Ops" },
      target: { type: "invite_code", id: `CODE-${n}` },
      at: "2026-12-27T10:00:00Z",
      ...(n === 2 && { reason: "For the meetup" }),
    }));
    server.use(...api.handlers());
    renderApp("/admin/record");
    expect(await screen.findByRole("cell", { name: "CODE-1" })).toBeInTheDocument();
    expect(screen.getAllByRole("cell", { name: "Made an invite code" })).toHaveLength(2);
    expect(screen.getByRole("cell", { name: "For the meetup" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "More" }));
    // An action this version doesn't know, by someone without an account.
    expect(await screen.findByRole("cell", { name: "something_new" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "gone" })).toBeInTheDocument();
  });

  it("says when there's nothing, or it can't be loaded", async () => {
    server.use(...operator().handlers());
    const first = renderApp("/admin/record");
    expect(await screen.findByText("Nothing yet.")).toBeInTheDocument();
    first.unmount();
    server.use(http.get("*/api/identity/operator/actions", () => HttpResponse.json({ message: "No" }, { status: 503 })));
    renderApp("/admin/record");
    expect(await screen.findByRole("alert")).toHaveTextContent("Couldn't load the record");
  });
});
