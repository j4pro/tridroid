import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent, waitFor } from "@solidjs/testing-library";

const { entries, Delete } = vi.hoisted(() => ({ Delete: vi.fn(() => Promise.resolve()), entries: [
  { name: "DCIM", path: "/DCIM", isDir: true, size: 0, modified: "2026-12-01T10:00:00Z", category: "folder" },
  { name: "notes.txt", path: "/notes.txt", isDir: false, size: 1500, modified: "2026-12-01T10:00:00Z", category: "document" },
] }));
vi.mock("../lib/api", () => ({
  api: {
    files: { List: vi.fn(() => Promise.resolve(entries)), Reload: vi.fn(() => Promise.resolve(entries)), Delete },
    system: { PasteboardFiles: vi.fn(() => Promise.resolve([])) },
    transfers: {}, settings: {},
  },
  on: () => () => {},
  EV: { files: "files:changed" },
  errorMessage: (e: unknown) => String(e),
}));

import Browser from "./Browser";
import Overlays from "../components/Overlays";
import { setDevices } from "../stores/devices";
import { setView, browse } from "../stores/nav";
import type { Device } from "../stores/types";

const device = { id: "d1", name: "Pixel", state: "ready", speed: "usb3", storages: [{ id: 1, name: "Internal storage", capacity: 1e11, free: 5e10 }] } as unknown as Device;

describe("Browser view", () => {
  it("lists entries, confirms deletes and explains phone-to-phone copy", async () => {
    setDevices([device]);
    setView("browse");
    render(() => <><Browser /><Overlays /></>);
    await screen.findByText("notes.txt");
    expect(screen.getByText("DCIM")).toBeInTheDocument();
    const pane = document.querySelector("[data-file-drop-target]") as HTMLElement;
    expect(pane.dataset.dev).toBe("d1");
    expect(pane.dataset.storage).toBe("1");
    expect(pane.dataset.dir).toBe("/");

    const row = screen.getByText("notes.txt").closest(".frow")!;
    fireEvent.mouseDown(row, { button: 0 });
    fireEvent.mouseUp(window);
    expect(row.classList.contains("sel")).toBe(true);

    fireEvent.keyDown(window, { key: "Backspace", metaKey: true });
    expect(await screen.findByText(/This can't be undone/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(Delete).toHaveBeenCalledWith("d1", 1, ["/notes.txt"]));

    fireEvent.mouseDown(screen.getByText("notes.txt").closest(".frow")!, { button: 0 });
    fireEvent.mouseUp(window);
    fireEvent.keyDown(window, { key: "c", metaKey: true });
    fireEvent.keyDown(window, { key: "v", metaKey: true });
    expect(await screen.findByText("Copying within the phone isn't supported over MTP — use Cut to move")).toBeInTheDocument();
  });

  it("opens a context menu with the file actions", async () => {
    setDevices([device]);
    render(() => <><Browser /><Overlays /></>);
    const row = (await screen.findByText("notes.txt")).closest(".frow")!;
    fireEvent.contextMenu(row);
    for (const label of ["Open", "Quick Look", "Download to…", "Download to Downloads", "Rename", "Move to…", "Copy path"]) {
      expect(screen.getByRole("menuitem", { name: new RegExp(`^${label.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}`) })).toBeInTheDocument();
    }
    expect(screen.getByRole("menuitem", { name: /^Delete/ })).toBeInTheDocument();
  });
});

describe("Browser navigation", () => {
  it("stays in the current subfolder when the phone's info refreshes (e.g. free space during an upload)", async () => {
    setDevices([device]);
    setView("browse");
    render(() => <><Browser /><Overlays /></>);
    fireEvent.dblClick((await screen.findByText("DCIM")).closest(".frow")!);
    await waitFor(() => expect((document.querySelector("[data-file-drop-target]") as HTMLElement).dataset.dir).toBe("/DCIM"));
    // devices:changed delivers a new object for the same phone with less free space.
    setDevices([{ ...device, storages: [{ ...(device.storages as any)[0], free: 4e10 }] } as unknown as Device]);
    await new Promise((r) => setTimeout(r, 20));
    expect((document.querySelector("[data-file-drop-target]") as HTMLElement).dataset.dir).toBe("/DCIM");
  });
});

describe("Browser navigation requests", () => {
  it("opens a folder requested while Browse was hidden (e.g. a Home card)", async () => {
    setDevices([device]);
    const { unmount } = render(() => <Browser />);
    await screen.findByText("notes.txt");
    unmount();
    browse(1, "/DCIM");
    render(() => <Browser />);
    await waitFor(() => expect((document.querySelector("[data-file-drop-target]") as HTMLElement).dataset.dir).toBe("/DCIM"));
  });
});
