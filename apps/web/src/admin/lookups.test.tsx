import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi, orgId } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

const at = "2026-12-01T10:00:00Z";
const oddId = "google-oauth2|a/b?c&d";

function setup(): FakeApi {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  const account = (id: string, displayName: string) => ({ id, displayName, createdAt: at, operator: false, organisations: [] });
  api.everyone = [
    {
      ...account(oddId, "Sam Rivera"),
      operator: true,
      inviteCode: { code: "ABCD-EFGH-JKMN", note: "meetup" },
      organisations: [{ id: orgId, name: "Sam's Shop", role: "owner" }],
    },
    account("b", "Samira"),
    account("c", "Samuel"),
    account("d", "Alex"),
  ];
  api.everywhere = [
    {
      id: orgId,
      name: "Sam's Shop",
      createdAt: at,
      members: [
        { id: "a".repeat(24), accountId: oddId, displayName: "Sam Rivera", role: "owner", joinedAt: at },
        { id: "b".repeat(24), accountId: "d", displayName: "Alex", role: "member", joinedAt: at },
      ],
    },
  ];
  server.use(...api.handlers());
  return api;
}

describe("finding people", () => {
  it("searches, a page at a time, and opens one", async () => {
    setup();
    const { router } = renderApp("/admin/people");
    await userEvent.type(await screen.findByLabelText("Start of a name, or an ID"), " sam {Enter}");
    await userEvent.click(await screen.findByRole("button", { name: "More" }));
    expect(await screen.findByRole("link", { name: "Samuel" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Alex" })).not.toBeInTheDocument();
    expect(router.state.location.search).toBe("?search=sam");

    await userEvent.click(screen.getByRole("link", { name: "Sam Rivera" }));
    expect(await screen.findByRole("heading", { name: "Sam Rivera" })).toBeInTheDocument();
    expect(screen.getByText(oddId)).toBeInTheDocument();
    expect(screen.getByText(/meetup/)).toBeInTheDocument();
    expect(within(screen.getByRole("main")).getByRole("link", { name: "Sam's Shop" })).toHaveAttribute("href", `/admin/organisations/${orgId}`);
  });

  it("says when nobody's found, or there's no such account", async () => {
    setup();
    const first = renderApp("/admin/people?search=zoe");
    expect(await screen.findByText("No people found.")).toBeInTheDocument();
    // Clearing the box finds everyone again.
    await userEvent.clear(screen.getByLabelText("Start of a name, or an ID"));
    await userEvent.click(screen.getByRole("button", { name: "Search" }));
    expect(await screen.findByRole("link", { name: "Samira" })).toBeInTheDocument();
    first.unmount();
    const second = renderApp("/admin/people/account?id=nobody");
    expect(await screen.findByText(/There's nothing here/)).toBeInTheDocument();
    second.unmount();
    renderApp("/admin/people/account?id=d");
    expect(await screen.findByText("Not in any.")).toBeInTheDocument();
    expect(screen.getByText("None, or a team's invite")).toBeInTheDocument();
  });

  it("says when the search fails", async () => {
    setup();
    server.use(http.get("*/api/identity/operator/accounts", () => HttpResponse.json({ message: "No" }, { status: 503 })));
    renderApp("/admin/people");
    expect(await screen.findByRole("alert")).toHaveTextContent("Couldn't load the people");
  });
});

describe("an organisation", () => {
  it("shows its projects, flags and keys, with nothing to change", async () => {
    const api = setup();
    const p = api.withProject();
    api.withFlag(p.id, { key: "new-checkout", environments: { development: { enabled: false, variant: "on" }, production: { enabled: true, variant: "on" } } });
    api.withFlag(p.id, { key: "banner" });
    api.keys.set(p.id, [{ id: "k", environment: "production", name: "Web app", hint: "tn_ababab", createdAt: at }]);
    const empty = api.withProject("Empty");
    renderApp("/admin/organisations");
    const found = await screen.findByRole("list", { name: "Found organisations" });
    await userEvent.click(within(found).getByRole("link", { name: "Sam's Shop" }));
    const project = await screen.findByRole("button", { name: "Web shop" });
    await userEvent.click(project);
    expect(project).toHaveAttribute("aria-expanded", "true");
    expect(await screen.findByText(/on in Production/)).toBeInTheDocument();
    expect(screen.getByText(/off everywhere/)).toBeInTheDocument();
    expect(await screen.findByText("tn_ababab…")).toBeInTheDocument();
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /revoke/i })).not.toBeInTheDocument();
    await userEvent.click(project);
    await userEvent.click(screen.getByRole("button", { name: empty.name }));
    expect(await screen.findByText("No SDK keys.")).toBeInTheDocument();
    expect(await screen.findByText("No flags found.")).toBeInTheDocument();
  });

  it("can be given a new owner, with a reason, which is recorded", async () => {
    setup();
    renderApp(`/admin/organisations/${orgId}`);
    const members = await screen.findByRole("list", { name: "Members" });
    expect(within(members).getAllByRole("button")).toHaveLength(1); // not for owners
    await userEvent.click(screen.getByRole("button", { name: "Make Alex an owner" }));
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await userEvent.click(screen.getByRole("button", { name: "Make Alex an owner" }));
    await userEvent.type(screen.getByLabelText("Reason"), " Sam left ");
    await userEvent.click(screen.getByRole("button", { name: "Make Alex an owner" }));
    expect(await within(members).findAllByText(/^Owner/)).toHaveLength(2);
    expect(screen.queryByLabelText("Reason")).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("link", { name: "Record" }));
    expect(await screen.findByRole("cell", { name: "Made a member an owner" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "Sam left" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Organisation" })).toHaveAttribute("href", `/admin/organisations/${orgId}`);
  });

  it("says why it can't be changed, or isn't there", async () => {
    const api = setup();
    const first = renderApp(`/admin/organisations/${orgId}`);
    await userEvent.click(await screen.findByRole("button", { name: "Make Alex an owner" }));
    api.everywhere[0]!.members[1]!.role = "owner"; // someone else just did
    await userEvent.type(screen.getByLabelText("Reason"), "x{Enter}");
    expect(await screen.findByRole("alert")).toHaveTextContent("They're an owner already");
    first.unmount();
    renderApp("/admin/organisations/01940000-0000-7000-8000-0000000000ff");
    expect(await screen.findByText(/There's nothing here/)).toBeInTheDocument();
  });
});
