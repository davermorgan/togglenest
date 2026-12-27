import { fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

const at = "2026-12-01T10:00:00Z";
const org = "01940000-0000-7000-8000-0000000000aa";

function setup(): FakeApi {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  api.everyone = [
    {
      id: "sam",
      displayName: "Sam",
      createdAt: at,
      operator: false,
      organisations: [],
    },
    {
      id: "ops",
      displayName: "Ops",
      createdAt: at,
      operator: true,
      organisations: [],
    },
  ];
  api.everywhere = [{ id: org, name: "Sam's Shop", createdAt: at, members: [] }];
  server.use(...api.handlers());
  return api;
}

const standing = () => screen.findByRole("region", { name: "Standing" });
const press = async (name: string) => userEvent.click(within(await standing()).getByRole("button", { name }));

describe("suspending and removing", () => {
  it("suspends an account for a while, changes it, and lifts it", async () => {
    const api = setup();
    renderApp("/admin/people/account?id=sam");
    expect(await standing()).toHaveTextContent("In good standing.");
    await press("Suspend");
    expect(await standing()).toHaveTextContent(/They can't use the web app/);
    await userEvent.type(screen.getByLabelText("Reason"), "Spamming");
    fireEvent.change(screen.getByLabelText(/Until/), {
      target: { value: "2099-01-02T03:04" },
    });
    await press("Suspend");
    expect(await screen.findByText(/until 02\/01\/2099, 03:04: Spamming/)).toBeInTheDocument();
    expect(api.everyone[0]?.suspended?.until).toBe(new Date("2099-01-02T03:04").toISOString());

    await press("Change the suspension");
    await userEvent.type(screen.getByLabelText("Reason"), "Still");
    await press("Suspend");
    expect(await screen.findByText(/until it's lifted: Still/)).toBeInTheDocument();

    await press("Lift the suspension");
    await userEvent.type(screen.getByLabelText("Reason"), "Sorted");
    await press("Lift");
    expect(await screen.findByText("In good standing.")).toBeInTheDocument();
  });

  it("removes one only once its name is typed", async () => {
    const api = setup();
    const { router } = renderApp("/admin/people/account?id=sam");
    await press("Remove");
    await userEvent.type(screen.getByLabelText("Reason"), "Asked to go");
    const go = screen.getByRole("button", { name: "Remove for good" });
    await userEvent.type(screen.getByLabelText(/to confirm/), "Sa");
    expect(go).toBeDisabled();
    await userEvent.type(screen.getByLabelText(/to confirm/), "m");
    await userEvent.click(go);
    await vi.waitFor(() => expect(router.state.location.pathname).toBe("/admin/people"));
    expect(api.everyone.map((a) => a.id)).toEqual(["ops"]);
  });

  it("can't touch an operator", async () => {
    setup();
    renderApp("/admin/people/account?id=ops");
    expect(await screen.findByRole("heading", { name: "Ops" })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Standing" })).not.toBeInTheDocument();
  });

  it("says apps carry on when an organisation is suspended, and stop when it's removed", async () => {
    setup();
    renderApp(`/admin/organisations/${org}`);
    await press("Suspend");
    expect(await standing()).toHaveTextContent(/keep getting its flags as they are now/);
    await press("Cancel");
    await press("Suspend");
    await userEvent.type(screen.getByLabelText("Reason"), "Unpaid");
    await press("Suspend");
    expect(await screen.findByText(/until it's lifted: Unpaid/)).toBeInTheDocument();
    await press("Lift the suspension");
    await userEvent.type(screen.getByLabelText("Reason"), "Paid{Enter}");
    expect(await screen.findByText("In good standing.")).toBeInTheDocument();
    await press("Remove");
    expect(await standing()).toHaveTextContent(/stop getting flags at once/);
  });

  it("finishes a removal that stopped part of the way", async () => {
    const api = setup();
    api.flagsDown = true;
    const { router } = renderApp(`/admin/organisations/${org}`);
    await press("Remove");
    await userEvent.type(screen.getByLabelText("Reason"), "Closed");
    await userEvent.type(screen.getByLabelText(/to confirm/), "Sam's Shop");
    await press("Remove for good");
    expect(await screen.findByText(/Try again to finish/)).toBeInTheDocument();
    expect(await screen.findByText(/didn't finish/)).toBeInTheDocument();
    api.flagsDown = false;
    await press("Remove for good");
    await vi.waitFor(() => expect(router.state.location.pathname).toBe("/admin/organisations"));
  });
});

describe("being suspended", () => {
  it("replaces every page with why", async () => {
    const api = new FakeApi().joined();
    api.account!.suspended = {
      reason: "Spamming",
      until: "2099-01-02T03:04:00Z",
    };
    server.use(...api.handlers());
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Your account is suspended" })).toBeInTheDocument();
    expect(screen.getByText(/Their reason: Spamming/)).toBeInTheDocument();
    expect(screen.getByText(/It ends on 2 January 2099/)).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Main" })).not.toBeInTheDocument();
  });

  it("says when the account is being removed", async () => {
    const api = new FakeApi().joined();
    api.account!.suspended = {};
    server.use(...api.handlers());
    renderApp("/");
    expect(await screen.findByText("It's being removed.")).toBeInTheDocument();
  });

  it("says so on an organisation's pages", async () => {
    const api = new FakeApi().joined();
    const p = api.withProject();
    const o = api.account!.organisations[0]!;
    o.suspended = { reason: "Unpaid" };
    server.use(...api.handlers());
    const { router } = renderApp(`/projects/${p.id}`);
    expect(await screen.findByText(/nothing in it can be changed.*The reason given: Unpaid/)).toBeInTheDocument();
    await router.navigate(`/organisations/${o.id}/people`);
    // Not the page being left, which says it too.
    await screen.findByRole("heading", { name: "People in Sam's Shop" });
    expect(await screen.findByText(/The reason given: Unpaid/)).toBeInTheDocument();
  });

  it("says when the organisation is being removed", async () => {
    const api = new FakeApi().joined();
    api.account!.organisations[0]!.suspended = {};
    server.use(...api.handlers());
    renderApp(`/organisations/${api.account!.organisations[0]!.id}`);
    expect(await screen.findByText(/is being removed/)).toBeInTheDocument();
  });
});
