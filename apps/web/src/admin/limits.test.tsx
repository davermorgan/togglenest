import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuth } from "react-oidc-context";
import { expect, it, vi } from "vitest";
import { http, HttpResponse } from "msw";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

const org = "01940000-0000-7000-8000-0000000000aa";

it("gives an organisation limits of its own, and takes them back", async () => {
  vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>);
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  api.everywhere = [{ id: org, name: "Alex's Team", createdAt: "2026-12-01T10:00:00Z", members: [] }];
  server.use(...api.handlers());
  renderApp(`/admin/organisations/${org}`);
  const limits = await screen.findByRole("region", { name: "Limits" });
  expect(limits).toHaveTextContent("Projects10Flags in each projectNo limit");

  await userEvent.click(within(limits).getByRole("button", { name: "Change the limits" }));
  await userEvent.click(within(limits).getByRole("button", { name: "Cancel" }));
  await userEvent.click(within(limits).getByRole("button", { name: "Change the limits" }));
  await userEvent.type(within(limits).getByLabelText("Projects"), "25");
  await userEvent.type(within(limits).getByLabelText("Reason"), "A big team");
  await userEvent.click(within(limits).getByRole("button", { name: "Save the limits" }));
  expect(await within(limits).findByText(/its own, instead of 10/)).toBeInTheDocument();
  expect(limits).toHaveTextContent("Projects25");
  expect(api.limits.own).toEqual({ projects: 25 });

  await userEvent.click(within(limits).getByRole("button", { name: "Change the limits" }));
  await userEvent.clear(within(limits).getByLabelText("Projects"));
  await userEvent.type(within(limits).getByLabelText("Reason"), "Not any more");
  await userEvent.click(within(limits).getByRole("button", { name: "Save the limits" }));
  await vi.waitFor(() => expect(api.limits.own).toEqual({}));
});

it("tells a member what the limit is", async () => {
  vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>);
  const api = new FakeApi().joined();
  server.use(
    http.post("*/api/flags/projects", () =>
      HttpResponse.json(
        {
          type: "/problems/limit-reached",
          title: "An organisation can have up to 1 project",
          status: 409,
          code: "limit_reached",
        },
        { status: 409, headers: { "Content-Type": "application/problem+json" } },
      ),
    ),
    ...api.handlers(),
  );
  renderApp(`/organisations/${api.account!.organisations[0]!.id}`);
  await userEvent.type(await screen.findByLabelText("Project name"), "Another");
  await userEvent.click(screen.getByRole("button", { name: "Create project" }));
  expect(await screen.findByText(/An organisation can have up to 1 project/)).toBeInTheDocument();
});
