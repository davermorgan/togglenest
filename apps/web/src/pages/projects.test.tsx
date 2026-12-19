import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi, orgId } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

let api: FakeApi;
beforeEach(() => {
  vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>);
  api = new FakeApi().joined();
  server.use(...api.handlers());
});

describe("projects", () => {
  it("lists projects and makes a new one", async () => {
    api.withProject("Web shop");
    const { router } = renderApp(`/organisations/${orgId}`);
    expect(await screen.findByRole("link", { name: /Web shop/ })).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Project name"), "Mobile app");
    await userEvent.click(screen.getByRole("button", { name: "Create project" }));
    expect(await screen.findByRole("heading", { name: "Mobile app" })).toBeInTheDocument();
    expect(router.state.location.pathname).toMatch(/^\/projects\//);
  });

  it("says when you're not in the organisation", async () => {
    renderApp("/organisations/01940000-0000-7000-8000-0000000000ff");
    expect(await screen.findByText(/Couldn't load the projects/)).toBeInTheDocument();
  });

  it("says when there's no such project", async () => {
    renderApp("/projects/01940000-0000-7000-8000-0000000000ff");
    expect(await screen.findByText(/There's nothing here, or it isn't yours/)).toBeInTheDocument();
  });
});

describe("flags", () => {
  it("turns a flag on in one environment only", async () => {
    const p = api.withProject();
    api.withFlag(p.id, { key: "new-checkout" });
    renderApp(`/projects/${p.id}`);
    const prod = await screen.findByRole("switch", { name: "new-checkout in Production" });
    expect(prod).not.toBeChecked();
    await userEvent.click(prod);
    expect(await screen.findByRole("switch", { name: "new-checkout in Production" })).toBeChecked();
    expect(screen.getByRole("switch", { name: "new-checkout in Development" })).not.toBeChecked();
    expect(api.updates[0]).toMatchObject({
      version: 1,
      environments: { production: { enabled: true, variant: "on" }, development: { enabled: false } },
    });
  });

  it("has no variant to choose for a boolean flag, and serves true when on", async () => {
    const p = api.withProject();
    api.withFlag(p.id, {
      key: "dark-mode",
      environments: { production: { enabled: false, variant: "off" }, development: { enabled: false, variant: "on" } },
    });
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("switch", { name: "dark-mode in Production" }));
    expect(await screen.findByRole("switch", { name: "dark-mode in Production" })).toBeChecked();
    expect(screen.queryByLabelText("dark-mode variant in Production")).not.toBeInTheDocument();
    expect(api.updates[0]).toMatchObject({ environments: { production: { enabled: true, variant: "on" } } });
  });

  it("chooses the variant a string flag serves", async () => {
    const p = api.withProject();
    api.withFlag(p.id, {
      key: "button-text",
      type: "string",
      variants: { control: "Buy now", treatment: "Add to basket" },
      environments: {
        production: { enabled: true, variant: "control" },
        development: { enabled: false, variant: "control" },
      },
    });
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("switch", { name: "button-text in Development" }));
    expect(api.updates[0]).toMatchObject({ environments: { development: { enabled: true, variant: "control" } } });
    expect(screen.getByLabelText("button-text variant in Production")).toBeInTheDocument();
  });

  it("says when someone else changed the flag", async () => {
    const p = api.withProject();
    api.withFlag(p.id, { key: "new-checkout", version: 1 });
    renderApp(`/projects/${p.id}`);
    const prod = await screen.findByRole("switch", { name: "new-checkout in Production" });
    // Someone else changes it first.
    api.flags.get(p.id)![0]!.version = 2;
    await userEvent.click(prod);
    expect(await screen.findByText(/Someone else changed this flag/)).toBeInTheDocument();
  });

  it("makes a boolean flag", async () => {
    const p = api.withProject();
    renderApp(`/projects/${p.id}`);
    expect(await screen.findByText(/Nothing in the nest yet/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "New flag" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Key"), "dark-mode");
    await userEvent.click(within(dialog).getByRole("button", { name: "Create flag" }));
    expect(await screen.findByText("dark-mode")).toBeInTheDocument();
    expect(api.flags.get(p.id)![0]).toMatchObject({ key: "dark-mode", variants: { on: true, off: false } });
  });

  it("makes a string flag from JSON variants, and says what's wrong with them", async () => {
    const p = api.withProject();
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("button", { name: "New flag" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Key"), "button-text");
    await userEvent.selectOptions(within(dialog).getByLabelText("Type"), "string");
    const variants = within(dialog).getByLabelText("Variants (JSON)");
    await userEvent.type(variants, "not json");
    expect(within(dialog).getByText(/must be JSON/)).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Create flag" })).toBeDisabled();
    await userEvent.clear(variants);
    await userEvent.paste('{"control":"Buy now","treatment":"Add to basket"}');
    await userEvent.click(within(dialog).getByRole("button", { name: "Create flag" }));
    expect(await screen.findByText("button-text")).toBeInTheDocument();
    expect(api.flags.get(p.id)![0]).toMatchObject({ type: "string", environments: { production: { variant: "control" } } });
  });

  it("says when the key is taken", async () => {
    const p = api.withProject();
    api.withFlag(p.id, { key: "dark-mode" });
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("button", { name: "New flag" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Key"), "dark-mode");
    await userEvent.click(within(dialog).getByRole("button", { name: "Create flag" }));
    expect(await within(dialog).findByText(/already a flag with that key/)).toBeInTheDocument();
  });

  it("deletes a flag after asking", async () => {
    const p = api.withProject();
    api.withFlag(p.id, { key: "old-thing" });
    vi.spyOn(window, "confirm").mockReturnValue(true);
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("button", { name: "Delete old-thing" }));
    expect(await screen.findByText(/Nothing in the nest yet/)).toBeInTheDocument();
  });
});

describe("SDK keys", () => {
  it("makes a key, shows its secret once, and revokes it", async () => {
    const p = api.withProject();
    vi.spyOn(window, "confirm").mockReturnValue(true);
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("tab", { name: "SDK keys" }));
    expect(await screen.findByText(/No SDK keys yet/)).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Key name"), "Web app");
    await userEvent.click(screen.getByRole("button", { name: "Create key" }));
    const shown = await screen.findByRole("status");
    expect(within(shown).getByText(/^tn_/)).toBeInTheDocument();
    expect(within(shown).getByText(/for Development/)).toBeInTheDocument();
    await userEvent.click(within(shown).getByRole("button", { name: "Done" }));
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    expect(await screen.findByText("tn_ababab…")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Revoke Web app" }));
    expect(await screen.findByText(/No SDK keys yet/)).toBeInTheDocument();
  });
});
