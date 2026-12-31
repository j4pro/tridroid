import { describe, it, expect } from "vitest";
import { render, screen } from "@solidjs/testing-library";
import Connect from "../views/Connect";
import StorageGauge from "./StorageGauge";
import type { Device } from "../stores/types";

describe("Connect view", () => {
  it("shows the three setup steps when no phone is attached", () => {
    render(() => <Connect device={undefined} />);
    expect(screen.getByText("Plug in your phone")).toBeInTheDocument();
    expect(screen.getByText("Unlock it")).toBeInTheDocument();
    expect(screen.getByText("Choose “File transfer”")).toBeInTheDocument();
  });
  it("shows the device's own message for charging-only", () => {
    const d = { id: "x", name: "Pixel 9", state: "charging-only", message: "On your phone, set USB to “File transfer”" } as unknown as Device;
    render(() => <Connect device={d} />);
    expect(screen.getByRole("heading").textContent).toContain("Pixel 9");
    expect(screen.getByText("On your phone, set USB to “File transfer”")).toBeInTheDocument();
  });
});

describe("StorageGauge", () => {
  it("shows used percent and free space", () => {
    render(() => <StorageGauge capacity={256e9} free={64e9} />);
    expect(screen.getByText("75%")).toBeInTheDocument();
    expect(screen.getByText("64.0 GB free")).toBeInTheDocument();
  });
});
