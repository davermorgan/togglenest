import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuth } from "react-oidc-context";
import { beforeEach, expect, it, vi } from "vitest";
import { NoticeText } from "../app/Notices";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

const org = "01940000-0000-7000-8000-0000000000aa";
const times = { startsAt: "2026-12-01T10:00:00Z", endsAt: "2099-01-01T10:00:00Z" };

it("makes links of https addresses, and of nothing else", () => {
  const { container } = render(
    <NoticeText message={"See [what's new](https://togglenest.com/new) or [this](javascript:alert(1)) <b>now</b>"} />,
  );
  expect(screen.getAllByRole("link")).toHaveLength(1);
  const link = screen.getByRole("link", { name: "what's new" });
  expect(link).toHaveAttribute("href", "https://togglenest.com/new");
  expect(link).toHaveAttribute("rel", "noopener noreferrer");
  expect(container).toHaveTextContent("See what's new or [this](javascript:alert(1)) <b>now</b>");
});

it("shows current notices until they're dismissed", async () => {
  const api = new FakeApi().joined();
  api.notices = [
    { id: "01940000-0000-7000-8000-00000000f001", message: "Down at ten", level: "warning", ...times },
    { id: "01940000-0000-7000-8000-00000000f002", message: "Rollouts have hatched", level: "information", ...times },
  ];
  server.use(...api.handlers());
  renderApp("/");
  const notices = await screen.findByRole("region", { name: "Notices" });
  expect(within(notices).getByRole("alert")).toHaveTextContent("Warning: Down at ten");
  await userEvent.click(within(notices).getAllByRole("button", { name: "Dismiss" })[0]!);
  expect(screen.queryByText(/Down at ten/)).not.toBeInTheDocument();
  expect(screen.getByText("Rollouts have hatched")).toBeInTheDocument();
  await vi.waitFor(() => expect(api.dismissed).toEqual(["01940000-0000-7000-8000-00000000f001"]));
});

it("posts a notice after a preview, changes it and ends it", async () => {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  server.use(...api.handlers());
  renderApp("/admin/notices");
  expect(await screen.findByText("None in the last year.")).toBeInTheDocument();
  await userEvent.type(screen.getByLabelText(/^Message/), "Down at ten");
  await userEvent.selectOptions(screen.getByLabelText("Kind"), "Warning");
  expect(screen.getByRole("group", { name: "Preview" })).toHaveTextContent("Warning: Down at ten");
  await userEvent.click(screen.getByRole("button", { name: "Post it" }));

  const posted = await screen.findByRole("list", { name: "Posted notices" });
  expect(posted).toHaveTextContent(/Showing now.*everyone/);
  expect(await screen.findByRole("region", { name: "Notices" })).toHaveTextContent("Down at ten");
  await vi.waitFor(() => expect(screen.getByLabelText(/^Message/)).toHaveValue(""));

  await userEvent.click(within(posted).getByRole("button", { name: "Edit" }));
  await userEvent.click(within(posted).getByRole("button", { name: "Cancel" }));
  await userEvent.click(within(posted).getByRole("button", { name: "Edit" }));
  await userEvent.type(within(posted).getByLabelText(/^Message/), " tomorrow");
  await userEvent.click(within(posted).getByRole("button", { name: "Save it" }));
  expect(await within(posted).findByText("Down at ten tomorrow")).toBeInTheDocument();

  await userEvent.click(within(posted).getByRole("button", { name: "End it now" }));
  expect(await within(posted).findByText("Ended")).toBeInTheDocument();
  expect(within(posted).queryByRole("button")).not.toBeInTheDocument();
});

it("posts to one organisation, from its page", async () => {
  const api = new FakeApi();
  api.operator = true;
  api.joined("Ops");
  api.everywhere = [{ id: org, name: "Alex's Team", createdAt: "2026-12-01T10:00:00Z", members: [] }];
  server.use(...api.handlers());
  renderApp(`/admin/organisations/${org}`);
  await userEvent.click(await screen.findByRole("link", { name: "Post a notice to them" }));
  expect(await screen.findByRole("link", { name: "Alex's Team" })).toBeInTheDocument();
  await userEvent.type(screen.getByLabelText(/^Message/), "Hello");
  await userEvent.click(screen.getByRole("button", { name: "Post it" }));
  await screen.findByRole("list", { name: "Posted notices" });
  expect(api.notices[0]?.organisationId).toBe(org);
});
