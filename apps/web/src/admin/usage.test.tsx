import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuth } from "react-oidc-context";
import { beforeEach, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

const org = "01940000-0000-7000-8000-0000000000aa";

function setup(): FakeApi {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  api.everywhere = [{ id: org, name: "Alex's Team", createdAt: "2026-12-01T10:00:00Z", members: [] }];
  server.use(...api.handlers());
  return api;
}

it("lists who asks for flags most, by organisation and by project", async () => {
  const api = setup();
  const project = { id: "01940000-0000-7000-8000-0000000000bb", name: "Web shop" };
  api.counts = [
    { organisationId: org, project, requests: 12345, single: 5, bulk: 12340, unchanged: 12000, refused: 7, previous: 99, days: [] },
  ];
  renderApp("/admin/usage");
  expect(await screen.findByRole("link", { name: "Alex's Team" })).toHaveAttribute("href", `/admin/organisations/${org}`);
  const row = screen.getAllByRole("row")[1]!;
  expect(within(row).getByText("12,345")).toBeInTheDocument();
  expect(within(row).getByText("99")).toBeInTheDocument();
  expect(within(row).getByText("7")).toBeInTheDocument();
  expect(within(row).getByRole("img")).toHaveAccessibleName("Requests each day: 0, 0, 0, 0, 0, 0, 12,345");
  expect(within(row).getByText("27/12/2026: 12,345")).toBeInTheDocument();
  expect(screen.queryByText("Web shop")).not.toBeInTheDocument();

  await userEvent.selectOptions(screen.getByLabelText("Count by"), "Projects");
  expect(await screen.findByText("Web shop")).toBeInTheDocument();
  await userEvent.selectOptions(screen.getByLabelText("Over"), "30 days");
  expect(await screen.findByText(/28\/11\/2026 to 27\/12\/2026/)).toBeInTheDocument();
});

it("says when there's nothing to count", async () => {
  setup();
  renderApp("/admin/usage");
  expect(await screen.findByText("No app has asked for flags in that time.")).toBeInTheDocument();
});
