import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuth } from "react-oidc-context";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeApi } from "../test/fakeApi";
import { renderApp, signedIn } from "../test/renderApp";
import { server } from "../test/setup";
import { status } from "./InviteCodes";

vi.mock("react-oidc-context", () => ({ useAuth: vi.fn() }));

beforeEach(() => vi.mocked(useAuth).mockReturnValue(signedIn as unknown as ReturnType<typeof useAuth>));

describe("invite codes", () => {
  it("lets operators make codes", async () => {
    const api = new FakeApi();
    api.operator = true;
    api.joined();
    server.use(...api.handlers());
    renderApp("/invite-codes");
    await userEvent.type(await screen.findByLabelText("Note"), "For Alex");
    await userEvent.click(screen.getByRole("button", { name: "Make a code" }));
    expect(await screen.findByRole("status")).toHaveTextContent(/New code: NEWC-ODE/);
    expect(await screen.findByRole("cell", { name: "For Alex" })).toBeInTheDocument();
  });

  it("tells anyone else it's for operators", async () => {
    server.use(...new FakeApi().joined().handlers());
    renderApp("/invite-codes");
    expect(await screen.findByText("Only operators can make invite codes.")).toBeInTheDocument();
  });

  it("describes each code's status", () => {
    const now = new Date("2026-12-14T00:00:00Z");
    const base = { code: "X", createdAt: "2026-12-01T00:00:00Z", expiresAt: "2026-12-20T00:00:00Z" };
    expect(status({ ...base, usedAt: "2026-12-02T00:00:00Z" }, now)).toBe("Used 02/12/2026");
    expect(status({ ...base, expiresAt: "2026-12-10T00:00:00Z" }, now)).toBe("Expired");
    expect(status(base, now)).toBe("Expires 20/12/2026");
  });
});
