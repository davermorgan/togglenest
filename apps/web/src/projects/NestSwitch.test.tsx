import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { NestSwitch } from "./NestSwitch";

describe("NestSwitch", () => {
  it("is an egg in the nest when off, and asks to hatch", async () => {
    const onChange = vi.fn();
    render(<NestSwitch label="new-checkout in Production" checked={false} onChange={onChange} />);
    const sw = screen.getByRole("switch", { name: "new-checkout in Production" });
    expect(sw).not.toBeChecked();
    expect(screen.getByText("Off · in the nest")).toBeInTheDocument();
    await userEvent.click(sw);
    expect(onChange).toHaveBeenCalledWith(true);
  });

  it("is a chick when on, and goes back in the nest", async () => {
    const onChange = vi.fn();
    render(<NestSwitch label="new-checkout in Production" checked onChange={onChange} />);
    const sw = screen.getByRole("switch", { name: "new-checkout in Production" });
    expect(sw).toBeChecked();
    expect(screen.getByText("On · hatched")).toBeInTheDocument();
    await userEvent.click(sw);
    expect(onChange).toHaveBeenCalledWith(false);
  });

  it("does nothing while disabled", async () => {
    const onChange = vi.fn();
    render(<NestSwitch label="new-checkout in Production" checked={false} onChange={onChange} disabled />);
    await userEvent.click(screen.getByRole("switch"));
    expect(onChange).not.toHaveBeenCalled();
  });
});
