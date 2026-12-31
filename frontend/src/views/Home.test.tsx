import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@solidjs/testing-library";

vi.mock("../lib/api", () => ({
  api: {
    files: { Scan: vi.fn(() => Promise.resolve()), ScanResult: vi.fn(() => Promise.resolve([null, false])) },
    system: { ChooseFiles: vi.fn(() => Promise.resolve([])) },
    transfers: {},
  },
  errorMessage: (e: unknown) => String(e),
}));

import Home from "./Home";
import { setDevices } from "../stores/devices";
import { applyScan } from "../stores/scan";
import { view, categoryPage } from "../stores/nav";
import { transfers } from "../stores/transfers";
import type { Device, ScanResult, Snapshot } from "../stores/types";

const device = {
  id: "d1", name: "Pixel 9 Pro", model: "Pixel 9 Pro", speed: "usb3", state: "ready", message: "",
  storages: [{ id: 65537, name: "Internal shared storage", capacity: 256e9, free: 100e9, removable: false }],
} as unknown as Device;

describe("Home", () => {
  it("renders six category cards from the scan, with sizes", () => {
    setDevices([device]);
    applyScan({
      dev: "d1", storage: 65537, done: true, files: 1300,
      totals: { image: { count: 1200, bytes: 1_200_000_000 }, video: { count: 4, bytes: 3e9 } },
    } as unknown as ScanResult);
    render(() => <Home />);
    expect(screen.getAllByTestId("category-card")).toHaveLength(6);
    const photos = screen.getByRole("button", { name: /Photos/ });
    expect(photos.textContent).toContain("1.2 GB");
    expect(photos.textContent).toContain("1,200");
    expect(screen.getByText("Pixel 9 Pro · USB 3")).toBeInTheDocument();
  });

  it("opens every video on the phone (not a filtered folder) when the Videos card is clicked", () => {
    setDevices([device]);
    render(() => <Home />);
    fireEvent.click(screen.getByRole("button", { name: /Videos/ }));
    expect(view()).toBe("category");
    expect(categoryPage()).toEqual({ storage: 65537, category: "video" });
  });

  it("lists the five most recent transfers", () => {
    setDevices([device]);
    const snap = (i: number) => ({ id: `j${i}`, title: `Job ${i}`, state: "completed", bytesTotal: 1e6, bytesDone: 1e6, spec: { direction: "download" }, finishedAt: new Date(2026, 11, 31, 10, i).toISOString() }) as unknown as Snapshot;
    transfers.setHistory([1, 2, 3, 4, 5, 6, 7].map(snap));
    render(() => <Home />);
    expect(screen.getAllByTestId("recent-row")).toHaveLength(5);
  });
});

describe("Home tips", () => {
  it("shows the device's advice, such as the USB 2.0 hint", () => {
    setDevices([{ ...device, speed: "usb2", message: "Connected at USB 2.0 — a USB 3 cable or port can be up to 10× faster" } as unknown as Device]);
    render(() => <Home />);
    expect(screen.getByText("Connected at USB 2.0 — a USB 3 cable or port can be up to 10× faster")).toBeInTheDocument();
  });
});
