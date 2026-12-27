import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";
import { status } from "./InviteCodes";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

const at = "2026-12-01T10:00:00Z";
const later = "2099-12-01T10:00:00Z";

function setup(): FakeApi {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  server.use(...api.handlers());
  return api;
}

describe("invite codes", () => {
  it("makes several at once, and copies them all", async () => {
    setup();
    const user = userEvent.setup(); // with a clipboard
    renderApp("/admin/invite-codes");
    await user.type(await screen.findByLabelText("Note"), "Meetup");
    const count = screen.getByLabelText("How many");
    await user.clear(count);
    await user.type(count, "3");
    await user.click(screen.getByRole("button", { name: "Make codes" }));
    const made = await screen.findByRole("status");
    expect(made).toHaveTextContent("3 new codes:");
    const codes = within(made).getAllByRole("listitem").map((c) => c.textContent);
    await user.click(within(made).getByRole("button", { name: "Copy them all" }));
    expect(await navigator.clipboard.readText()).toBe(codes.join("\n"));
    expect(await screen.findAllByText(/· Meetup/)).toHaveLength(3);
  });

  it("makes one unless asked for more", async () => {
    setup();
    renderApp("/admin/invite-codes");
    await userEvent.click(await screen.findByRole("button", { name: "Make codes" }));
    expect(await screen.findByRole("status")).toHaveTextContent(/New code:NEWC-ODE/);
    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
  });

  it("filters by note and state, and links to who used one", async () => {
    const api = setup();
    api.inviteCodes = [
      { code: "USED", note: "meetup", createdAt: at, expiresAt: later, usedAt: at, usedBy: { id: "a|b", displayName: "Sam" } },
      { code: "FREE", note: "meetup", createdAt: at, expiresAt: later },
      { code: "OTHER", note: "letter", createdAt: at, expiresAt: later },
    ];
    const { router } = renderApp("/admin/invite-codes");
    expect(await screen.findByText("OTHER")).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Start of the note"), "meet");
    await userEvent.click(screen.getByRole("button", { name: "Filter" }));
    expect(await screen.findByText("FREE")).toBeInTheDocument();
    expect(screen.queryByText("OTHER")).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("State"), "Used");
    expect(await screen.findByRole("link", { name: "Sam" })).toHaveAttribute("href", "/admin/people/account?id=a%7Cb");
    expect(screen.queryByText("FREE")).not.toBeInTheDocument();
    expect(router.state.location.search).toBe("?note=meet&state=used");
    await userEvent.selectOptions(screen.getByLabelText("State"), "Expired");
    expect(await screen.findByText("No invite codes found.")).toBeInTheDocument();
  });

  it("revokes an unused one, with a reason", async () => {
    const api = setup();
    api.inviteCodes = [
      { code: "FREE", createdAt: at, expiresAt: later },
      { code: "OLD", createdAt: at, expiresAt: at },
    ];
    renderApp("/admin/invite-codes");
    await userEvent.click(await screen.findByRole("button", { name: "Revoke FREE" }));
    expect(screen.queryByRole("button", { name: "Revoke OLD" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await userEvent.click(screen.getByRole("button", { name: "Revoke FREE" }));
    await userEvent.type(screen.getByLabelText("Reason"), "Leaked{Enter}");
    expect(await screen.findByText("Revoked 27/12/2026")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Revoke FREE" })).not.toBeInTheDocument();
  });

  it("says when one was used first", async () => {
    const api = setup();
    api.inviteCodes = [{ code: "FREE", createdAt: at, expiresAt: later }];
    renderApp("/admin/invite-codes");
    await userEvent.click(await screen.findByRole("button", { name: "Revoke FREE" }));
    api.inviteCodes[0]!.usedAt = at;
    await userEvent.type(screen.getByLabelText("Reason"), "Leaked{Enter}");
    expect(await screen.findByRole("alert")).toHaveTextContent("That code has been used");
  });

  it("counts who joined and what they made, however many there are", async () => {
    const api = setup();
    api.joinedOrganisations = Array.from({ length: 250 }, (_, i) => `01940000-0000-7000-8000-${String(i).padStart(12, "0")}`);
    renderApp("/admin/invite-codes?note=meet");
    // The fake says every organisation has a project, and one a request has a key.
    expect(await screen.findByLabelText("Who joined")).toHaveTextContent("Joined250Made a project250Made an SDK key3");
    expect(screen.getByText(/For notes starting “meet”/)).toBeInTheDocument();
  });

  it("says when they can't be counted", async () => {
    setup();
    server.use(http.get("*/api/identity/operator/joined", () => HttpResponse.json({ message: "No" }, { status: 503 })));
    renderApp("/admin/invite-codes");
    expect(await screen.findByRole("alert")).toHaveTextContent("Couldn't count who joined");
  });

  it("describes each code's status", () => {
    const now = new Date("2026-12-14T00:00:00Z");
    const base = { code: "X", createdAt: "2026-12-01T00:00:00Z", expiresAt: "2026-12-20T00:00:00Z" };
    expect(status({ ...base, usedAt: "2026-12-02T00:00:00Z" }, now)).toBe("Used 02/12/2026");
    expect(status({ ...base, revokedAt: "2026-12-03T00:00:00Z" }, now)).toBe("Revoked 03/12/2026");
    expect(status({ ...base, expiresAt: "2026-12-10T00:00:00Z" }, now)).toBe("Expired");
    expect(status(base, now)).toBe("Expires 20/12/2026");
  });
});
