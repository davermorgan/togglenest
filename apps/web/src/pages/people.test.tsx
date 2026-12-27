import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useAuth } from "react-oidc-context";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi, member, orgId } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

const people = `/organisations/${orgId}/people`;
let api: FakeApi;
beforeEach(() => {
  vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>);
  vi.spyOn(window, "confirm").mockReturnValue(true);
  api = new FakeApi().joined();
  server.use(...api.handlers());
});
afterEach(() => vi.restoreAllMocks());

describe("people in an organisation", () => {
  it("says when an operator made someone an owner", async () => {
    const api = new FakeApi().joined();
    api.members.push({ ...member("b", "Alex", "owner"), madeOwnerByOperatorAt: "2026-12-27T10:00:00Z" });
    server.use(...api.handlers());
    renderApp(`/organisations/${orgId}/people`);
    expect(await screen.findByText(/made an owner by Togglenest's operators on 27\/12\/2026/)).toBeInTheDocument();
  });

  it("lets an owner invite someone, and withdraw it", async () => {
    renderApp(`/organisations/${orgId}`);
    await userEvent.click(await screen.findByRole("link", { name: "People" }));
    expect(await screen.findByRole("heading", { name: "People in Sam's Shop" })).toBeInTheDocument();
    await userEvent.type(await screen.findByLabelText("Who it's for"), "Alex");
    await userEvent.selectOptions(screen.getByLabelText("Role"), "Owner");
    await userEvent.click(screen.getByRole("button", { name: "Make an invite" }));
    expect(await screen.findByRole("status")).toHaveTextContent("TEAM-CODE-XYZW");
    expect(await screen.findByText("Alex · Owner · expires 03/01/2027")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Withdraw Alex" }));
    await waitFor(() => expect(screen.queryByText("Waiting to be used")).not.toBeInTheDocument());
  });

  it("lets an owner change roles and remove people, but keeps one owner", async () => {
    api.members.push(member("b", "Alex", "member"));
    renderApp(people);
    expect(await screen.findByLabelText("Role for Sam Rivera")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Leave" })).toBeDisabled();
    await userEvent.selectOptions(screen.getByLabelText("Role for Alex"), "Owner");
    await waitFor(() => expect(screen.getByRole("button", { name: "Leave" })).toBeEnabled());
    await userEvent.click(screen.getByRole("button", { name: "Remove Alex" }));
    await waitFor(() => expect(screen.queryByText("Alex")).not.toBeInTheDocument());
    expect(vi.mocked(window.confirm).mock.calls[0]?.[0]).toMatch(/SDK keys keep working/);
  });

  it("lets a member see everyone and leave, and nothing else", async () => {
    api.members = [member("b", "Alex", "owner"), member("c", "Pat", "member"), member("a", "Sam Rivera", "member", true)];
    const { router } = renderApp(people);
    const list = await screen.findByRole("list", { name: "People" });
    expect(within(list).getAllByRole("button")).toHaveLength(1);
    expect(within(list).queryByRole("combobox")).not.toBeInTheDocument();
    expect(screen.queryByText("Invite a teammate")).not.toBeInTheDocument();
    vi.mocked(window.confirm).mockReturnValueOnce(false);
    await userEvent.click(screen.getByRole("button", { name: "Leave" }));
    expect(router.state.location.pathname).toBe(people);
    await userEvent.click(screen.getByRole("button", { name: "Leave" }));
    expect(await screen.findByText(/not in any organisation/)).toBeInTheDocument();
  });

  it("says what went wrong", async () => {
    api.members.push(member("b", "Alex", "owner"));
    const refuse = (title: string) => HttpResponse.json({ type: "x", title, status: 409, code: "x" }, { status: 409 });
    server.use(
      http.put("*/members/:id", () => refuse("No change")),
      http.delete("*/members/:id", () => refuse("No removing")),
      http.post("*/organisations/:org/invites", () => refuse("Too many")),
    );
    renderApp(people);
    await userEvent.selectOptions(await screen.findByLabelText("Role for Alex"), "Member");
    expect(await screen.findByText("Couldn't change the role: No change")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Remove Alex" }));
    expect(await screen.findByText("Couldn't remove them: No removing")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Make an invite" }));
    expect(await screen.findByText("Couldn't make the invite: Too many")).toBeInTheDocument();
  });

  it("hides organisations you aren't in", async () => {
    renderApp("/organisations/other/people");
    expect(await screen.findByText(/isn't yours to see/)).toBeInTheDocument();
  });
});

describe("joining a team", () => {
  const use = async (code: string) => {
    await userEvent.clear(await screen.findByLabelText("Team invite code"));
    await userEvent.type(screen.getByLabelText("Team invite code"), code);
    await userEvent.click(screen.getByRole("button", { name: "Join the team" }));
  };

  it("adds the organisation and opens it", async () => {
    const { router } = renderApp("/");
    await userEvent.click(await screen.findByRole("link", { name: "Join a team" }));
    await use("ABCD-EFGH-JKMN");
    expect(await screen.findByRole("link", { name: "Alex's Team" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/organisations/${api.team.id}`);
  });

  it("says why a code doesn't work", async () => {
    renderApp("/join-team");
    await use("NOPE");
    expect(await screen.findByText(/may have been used or withdrawn/)).toBeInTheDocument();
    await use("FULL");
    expect(await screen.findByText(/no room/)).toBeInTheDocument();
    api.account!.organisations.push(api.team);
    await use("ABCD-EFGH-JKMN");
    expect(await screen.findByText(/already in that organisation/)).toBeInTheDocument();
    server.use(http.post("*/me/organisations", () => HttpResponse.json({ message: "Down" }, { status: 502 })));
    await use("X");
    expect(await screen.findByText("Couldn't join: Down")).toBeInTheDocument();
  });
});
