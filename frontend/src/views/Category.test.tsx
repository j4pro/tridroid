import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@solidjs/testing-library";

const { ByCategory, Scan } = vi.hoisted(() => ({
  ByCategory: vi.fn(() => Promise.resolve({ done: true, entries: [
    { name: "IMG_2.jpg", path: "/DCIM/Camera/IMG_2.jpg", isDir: false, size: 3e6, modified: "2026-12-30T10:00:00Z", category: "image" },
    { name: "shot.png", path: "/Pictures/Screenshots/shot.png", isDir: false, size: 4e5, modified: "2026-12-29T10:00:00Z", category: "image" },
    { name: "meme.jpeg", path: "/WhatsApp/Media/meme.jpeg", isDir: false, size: 1e5, modified: "2026-12-28T10:00:00Z", category: "image" },
  ] })),
  Scan: vi.fn(() => Promise.resolve()),
}));
vi.mock("../lib/api", () => ({
  api: { files: { ByCategory, Scan, Open: vi.fn(), Preview: vi.fn(), Delete: vi.fn() }, system: {}, transfers: {} },
  on: () => () => {}, EV: {}, errorMessage: String,
}));

import Category from "./Category";
import Overlays from "../components/Overlays";
import { setDevices } from "../stores/devices";
import { openCategory, view, location } from "../stores/nav";
import { applyScan } from "../stores/scan";
import type { Device, ScanResult } from "../stores/types";

const device = { id: "d1", name: "Pixel", state: "ready", speed: "usb2", storages: [{ id: 65537, name: "Internal", capacity: 1e11, free: 5e10 }] } as unknown as Device;

describe("Category view", () => {
  it("shows every photo on the phone, from all folders", async () => {
    setDevices([device]);
    applyScan({ dev: "d1", storage: 65537, done: true, files: 3, totals: {} } as unknown as ScanResult);
    openCategory(65537, "image");
    render(() => <><Category /><Overlays /></>);
    expect(await screen.findByText("IMG_2.jpg")).toBeInTheDocument();
    expect(screen.getByText("shot.png")).toBeInTheDocument();
    expect(screen.getByText("meme.jpeg")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("Photos");
    expect(ByCategory).toHaveBeenCalledWith("d1", 65537, "image");
  });

  it("can jump to the folder a file lives in", async () => {
    setDevices([device]);
    openCategory(65537, "image");
    render(() => <><Category /><Overlays /></>);
    const tile = (await screen.findByText("shot.png")).closest("[data-index]")!;
    fireEvent.contextMenu(tile);
    fireEvent.click(screen.getByRole("menuitem", { name: /Show in folder/ }));
    expect(view()).toBe("browse");
    expect(location()).toEqual({ storage: 65537, path: "/Pictures/Screenshots" });
  });
});

describe("Category view stability", () => {
  it("keeps the list (and so the scroll position) when the phone's info refreshes", async () => {
    setDevices([device]);
    openCategory(65537, "document");
    render(() => <Category />);
    await screen.findByText("IMG_2.jpg");
    const list = document.querySelector(".fgrid, .flist-body")!;
    // devices:changed delivers a new object for the same phone (e.g. free space changed).
    setDevices([{ ...device, storages: [{ ...(device.storages as any)[0], free: 4e10 }] } as unknown as Device]);
    expect(screen.queryByText("IMG_2.jpg")).toBeInTheDocument();
    expect(document.querySelector(".fgrid, .flist-body")).toBe(list); // same element: not torn down and rebuilt
  });
});
