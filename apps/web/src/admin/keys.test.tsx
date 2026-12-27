import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

const org = "01940000-0000-7000-8000-0000000000aa";
const project = "01940000-0000-7000-8000-0000000000bb";

function setup(): FakeApi {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  api.projects = [
    { id: project, organisationId: org, name: "Web shop", environments: [{ key: "production", name: "Production" }], createdAt: "2026-12-01T10:00:00Z" },
  ];
  api.keys.set(project, [
    { id: "01940000-0000-7000-8000-0000000000cc", environment: "production", name: "Web app", hint: "tn_abc123", createdAt: "2026-12-01T10:00:00Z" },
  ]);
  server.use(...api.handlers());
  return api;
}

async function find(secret: string) {
  await userEvent.type(await screen.findByLabelText("Secret"), secret);
  await userEvent.click(screen.getByRole("button", { name: "Find it" }));
}

describe("leaked SDK keys", () => {
  it("finds one from its secret, and revokes it with a reason", async () => {
    setup();
    const { router } = renderApp("/admin/sdk-keys");
    await find("tn_abc123456");
    const key = await screen.findByRole("region", { name: "The key" });
    expect(key).toHaveTextContent("Web app tn_abc123…EnvironmentProductionProjectWeb shop");
    expect(within(key).getByRole("link")).toHaveAttribute("href", `/admin/organisations/${org}`);
    // The secret isn't left lying about.
    expect(screen.getByLabelText("Secret")).toHaveValue("");
    expect(router.state.location.search).toBe("");
    expect(key).toHaveTextContent(/stop getting flags at once/);
    await userEvent.type(within(key).getByLabelText("Reason"), "On GitHub");
    await userEvent.click(within(key).getByRole("button", { name: "Revoke this key" }));
    expect(await within(key).findByRole("status")).toHaveTextContent("Revoked 27/12/2026: On GitHub");
    expect(within(key).queryByRole("button")).not.toBeInTheDocument();
  });

  it("says when no key has it", async () => {
    setup();
    renderApp("/admin/sdk-keys");
    await find("tn_nothing");
    expect(await screen.findByText(/No key here has that secret/)).toBeInTheDocument();
  });

  it("says when it can't look, or can't revoke", async () => {
    const api = setup();
    renderApp("/admin/sdk-keys");
    await find("tn_abc123456");
    const key = await screen.findByRole("region", { name: "The key" });
    api.keys.get(project)![0]!.revoked = { at: "2026-12-26T10:00:00Z", reason: "x" };
    await userEvent.type(within(key).getByLabelText("Reason"), "On GitHub{Enter}");
    expect(await within(key).findByRole("alert")).toHaveTextContent("already been revoked");
    server.use(http.post("*/api/flags/operator/sdk-keys/find", () => HttpResponse.json({}, { status: 503 })));
    await find("tn_x");
    expect(await screen.findByText(/Couldn't look for the key/)).toBeInTheDocument();
  });

  it("tells the project's members why, and lets them clear it away", async () => {
    const api = setup();
    api.keys.get(project)![0]!.revoked = { at: "2026-12-26T10:00:00Z", reason: "On GitHub." };
    const confirm = vi.spyOn(window, "confirm");
    renderApp(`/projects/${project}`);
    await userEvent.click(await screen.findByRole("tab", { name: "SDK keys" }));
    expect(await screen.findByText(/Revoked by Togglenest's operators on 26\/12\/2026: On GitHub\./)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Remove Web app" }));
    expect(await screen.findByText(/No SDK keys yet/)).toBeInTheDocument();
    expect(confirm).not.toHaveBeenCalled(); // it does nothing any more
  });

  it("has its own record, naming operators who have an account", async () => {
    const api = setup();
    const action = (id: string, operator: string) => ({
      id, action: "sdk_key_revoked", operator: { id: operator }, reason: "On GitHub", at: "2026-12-27T10:00:00Z",
      target: { type: "sdk_key", id: `${org}/${project}/k` },
    });
    api.everyone = [{ id: "ops", displayName: "Ops", createdAt: "2026-12-01T10:00:00Z", operator: true, organisations: [] }];
    api.keyActions = [action("1", "ops"), action("2", "someone-else")];
    renderApp("/admin/record");
    const lists = await screen.findByRole("navigation", { name: "Record of" });
    await userEvent.click(within(lists).getByRole("link", { name: "Projects, SDK keys and limits" }));
    expect(await screen.findByRole("cell", { name: "Ops" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "someone-else" })).toBeInTheDocument();
    expect(screen.getAllByRole("cell", { name: "Revoked an SDK key" })).toHaveLength(2);
    expect(screen.getAllByRole("link", { name: "Organisation" })[0]).toHaveAttribute("href", `/admin/organisations/${org}`);
  });
});
