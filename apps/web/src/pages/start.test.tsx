import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi, orgId } from "../test/fakeApi";
import { renderApp, signedIn, signedOut } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));
const auth = vi.mocked(useAuth);

let api: FakeApi;
beforeEach(() => {
  api = new FakeApi();
  auth.mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>);
});

describe("signed out", () => {
  it("says what Togglenest is and offers sign-in", async () => {
    const signinRedirect = vi.fn(() => Promise.resolve());
    auth.mockReturnValue({ ...signedOut, signinRedirect } as unknown as ReturnType<typeof useAuth>);
    renderApp("/");
    expect(screen.getByRole("heading", { name: "Togglenest" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(signinRedirect).toHaveBeenCalled();
  });

  it("sends signed-in pages back to the start", async () => {
    auth.mockReturnValue(signedOut as unknown as ReturnType<typeof useAuth>);
    renderApp("/projects/x");
    expect(await screen.findByRole("button", { name: "Sign in" })).toBeInTheDocument();
  });

  it("waits while sign-in loads", () => {
    auth.mockReturnValue({ ...signedOut, isLoading: true } as unknown as ReturnType<typeof useAuth>);
    renderApp("/");
    expect(screen.getByLabelText("Loading")).toBeInTheDocument();
  });
});

describe("joining", () => {
  it("joins with an invite code, then shows the organisation", async () => {
    server.use(...api.handlers());
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Join Togglenest" })).toBeInTheDocument();
    expect(screen.getByLabelText("Your name")).toHaveValue("Sam Rivera");
    await userEvent.type(screen.getByLabelText("Invite code"), "ABCD-EFGH-JKMN");
    await userEvent.click(screen.getByRole("button", { name: "Join" }));
    expect(await screen.findByRole("heading", { name: "Sam's Shop" })).toBeInTheDocument();
    expect(await screen.findByText(/No projects yet/)).toBeInTheDocument();
  });

  it("says when the code is missing or wrong", async () => {
    server.use(...api.handlers());
    renderApp("/");
    await userEvent.click(await screen.findByRole("button", { name: "Join" }));
    expect(await screen.findByText("You need an invite code to join.")).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Invite code"), "NOPE");
    await userEvent.click(screen.getByRole("button", { name: "Join" }));
    expect(await screen.findByText(/isn't valid/)).toBeInTheDocument();
  });

  it("lets operators join without a code", async () => {
    api.operator = true;
    server.use(...api.handlers());
    renderApp("/");
    await userEvent.type(await screen.findByLabelText(/Organisation name/), "Ops Org");
    await userEvent.click(screen.getByRole("button", { name: "Join" }));
    expect(await screen.findByRole("link", { name: "Invite codes" })).toBeInTheDocument();
  });

  it("says when anything else goes wrong", async () => {
    server.use(...api.handlers());
    // Added last, so it comes first.
    server.use(http.post("*/api/identity/me", () => HttpResponse.json({ message: "Gateway down" }, { status: 502 })));
    renderApp("/");
    await userEvent.type(await screen.findByLabelText("Invite code"), "X");
    await userEvent.click(screen.getByRole("button", { name: "Join" }));
    expect(await screen.findByText("Couldn't join: Gateway down")).toBeInTheDocument();
  });
});

describe("signed in", () => {
  it("goes to the first organisation", async () => {
    api.joined();
    server.use(...api.handlers());
    const { router } = renderApp("/");
    expect(await screen.findByRole("heading", { name: "Sam's Shop" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/organisations/${orgId}`);
  });

  it("says when the account can't be loaded", async () => {
    server.use(http.get("*/api/identity/me", () => HttpResponse.json({ message: "Boom" }, { status: 500 })));
    renderApp("/");
    expect(await screen.findByText("Couldn't load your account: Boom")).toBeInTheDocument();
  });

  it("asks you to sign in again when signed out", async () => {
    server.use(http.get("*/api/identity/me", () => HttpResponse.json({ message: "Unauthorized" }, { status: 401 })));
    renderApp("/");
    expect(await screen.findByText(/You've been signed out/)).toBeInTheDocument();
  });

  it("copes with no organisations", async () => {
    api.joined();
    api.account!.organisations = [];
    server.use(...api.handlers());
    renderApp("/");
    expect(await screen.findByText(/not in any organisation/)).toBeInTheDocument();
  });

  it("logs out", async () => {
    const removeUser = vi.fn(() => Promise.resolve());
    auth.mockReturnValue({ ...signedIn, removeUser } as unknown as ReturnType<typeof useAuth>);
    api.joined();
    server.use(...api.handlers());
    renderApp("/nowhere");
    expect(await screen.findByRole("heading", { name: "There's nothing here" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Log out" }));
    expect(removeUser).toHaveBeenCalled();
  });
});
