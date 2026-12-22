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

  it("targets a boolean flag: a rule for the team, and 10% of everyone else", async () => {
    const p = api.withProject();
    api.withFlag(p.id, { key: "new-checkout" });
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("button", { name: "Targeting for new-checkout in Production" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/No rules yet/)).toBeInTheDocument();
    expect(within(dialog).getByText(/everyone in the project can see it/)).toBeInTheDocument();

    await userEvent.click(within(dialog).getByRole("button", { name: "Add rule" }));
    await userEvent.type(within(dialog).getByLabelText("Rule 1 name"), "Our team");
    await userEvent.type(within(dialog).getByLabelText("Rule 1 condition 1 attribute"), "email");
    await userEvent.selectOptions(within(dialog).getByLabelText("Rule 1 condition 1 operator"), "endsWith");
    await userEvent.type(within(dialog).getByLabelText("Rule 1 condition 1 values"), "@togglenest.com");
    expect(within(dialog).getByLabelText("Rule 1 variant")).toHaveValue("on");

    await userEvent.selectOptions(within(dialog).getByLabelText("Everyone else serves"), "rollout");
    const hatched = within(dialog).getByLabelText("Everyone else hatched percent");
    expect(hatched).toHaveValue(10);
    await userEvent.click(within(dialog).getByRole("button", { name: "Save targeting" }));

    expect(await screen.findByRole("button", { name: "Targeting for new-checkout in Production: 1 rule · 10% hatched" })).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(api.updates[0]!.environments["production"]).toEqual({
      enabled: false,
      variant: "on",
      rollout: [
        { variant: "on", weight: 100 },
        { variant: "off", weight: 900 },
      ],
      rules: [
        { name: "Our team", conditions: [{ attribute: "email", operator: "endsWith", values: ["@togglenest.com"] }], serve: { variant: "on" } },
      ],
    });

    // Switching it on keeps the targeting's default.
    await userEvent.click(screen.getByRole("switch", { name: "new-checkout in Production" }));
    expect(await screen.findByRole("switch", { name: "new-checkout in Production" })).toBeChecked();
    expect(api.updates[1]!.environments["production"]).toMatchObject({ enabled: true, variant: "on", rules: [{ name: "Our team" }] });
  });

  it("won't save targeting that doesn't add up, and edits rules in order", async () => {
    const p = api.withProject();
    api.withFlag(p.id, {
      key: "button-text",
      type: "string",
      variants: { control: "Buy now", treatment: "Add to basket" },
      environments: {
        production: {
          enabled: true,
          variant: "control",
          rules: [
            { name: "Pro", conditions: [{ attribute: "plan", operator: "in", values: ["pro", 1] }], serve: { variant: "treatment" } },
            { conditions: [{ attribute: "age", operator: "lessThan", values: [18] }], serve: { variant: "control" } },
          ],
        },
        development: { enabled: false, variant: "control" },
      },
    });
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("button", { name: "Targeting for button-text in Production: 2 rules" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("Rule 1 condition 1 values")).toHaveValue("pro, 1");
    const save = within(dialog).getByRole("button", { name: "Save targeting" });

    // A rollout that doesn't add up stops saving, and says why.
    await userEvent.selectOptions(within(dialog).getByLabelText("Everyone else serves"), "rollout");
    const control = within(dialog).getByLabelText("Everyone else control percent");
    await userEvent.clear(control);
    await userEvent.type(control, "30");
    expect(within(dialog).getByText(/Everyone else: The shares add up to 80%/)).toBeInTheDocument();
    expect(save).toBeDisabled();
    await userEvent.clear(control);
    await userEvent.type(control, "50");
    expect(save).toBeEnabled();

    // A condition needs a value; a comparison needs one number.
    await userEvent.click(within(dialog).getAllByRole("button", { name: "Add condition" })[0]!);
    expect(within(dialog).getByText(/"Pro": Say which attribute/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove rule 1 condition 2" }));
    await userEvent.type(within(dialog).getByLabelText("Rule 2 condition 1 values"), ", 20");
    expect(within(dialog).getByText(/Rule 2: Compare with one number/)).toBeInTheDocument();
    await userEvent.clear(within(dialog).getByLabelText("Rule 2 condition 1 values"));
    await userEvent.type(within(dialog).getByLabelText("Rule 2 condition 1 values"), "21");

    // Move the second rule up, and serve it a rollout.
    await userEvent.click(within(dialog).getByRole("button", { name: "Move rule 2 up" }));
    expect(within(dialog).getByLabelText("Rule 2 name")).toHaveValue("Pro");
    await userEvent.selectOptions(within(dialog).getByLabelText("Rule 1 serves"), "rollout");
    expect(within(dialog).getByLabelText("Rule 1 treatment percent")).toHaveValue(50);
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove rule 2" }));
    await userEvent.click(save);

    await screen.findByRole("button", { name: "Targeting for button-text in Production: 1 rule · a rollout" });
    expect(api.updates[0]!.environments["production"]).toEqual({
      enabled: true,
      variant: "control",
      rollout: [
        { variant: "control", weight: 500 },
        { variant: "treatment", weight: 500 },
      ],
      rules: [
        {
          conditions: [{ attribute: "age", operator: "lessThan", values: [21] }],
          serve: {
            rollout: [
              { variant: "control", weight: 500 },
              { variant: "treatment", weight: 500 },
            ],
          },
        },
      ],
    });
  });

  it("keeps the dialog open and says why when saving fails", async () => {
    const p = api.withProject();
    api.withFlag(p.id, { key: "new-checkout", version: 1 });
    renderApp(`/projects/${p.id}`);
    await userEvent.click(await screen.findByRole("button", { name: "Targeting for new-checkout in Development" }));
    const dialog = await screen.findByRole("dialog");
    api.flags.get(p.id)![0]!.version = 2;
    await userEvent.click(within(dialog).getByRole("button", { name: "Save targeting" }));
    expect(await within(dialog).findByText(/Someone else changed this flag/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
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
