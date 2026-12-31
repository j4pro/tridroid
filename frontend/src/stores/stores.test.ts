import { describe, it, expect } from "vitest";
import { setDevices, activeDevice, readyDevice, selectDevice, speedLabel } from "./devices";
import { browse, view, location, categoryFilter } from "./nav";
import { confirmDialog, resolveConfirm, pendingConfirm } from "./ui";
import type { Device } from "./types";

const dev = (id: string, state: string) => ({ id, name: id, state, speed: "usb2", storages: [] }) as unknown as Device;

describe("devices store", () => {
  it("prefers the first ready device when nothing is selected", () => {
    setDevices([dev("a", "locked"), dev("b", "ready")]);
    expect(activeDevice()?.id).toBe("b");
    expect(readyDevice()?.id).toBe("b");
  });
  it("honours an explicit selection and reports it not ready", () => {
    setDevices([dev("a", "locked"), dev("b", "ready")]);
    selectDevice("a");
    expect(activeDevice()?.id).toBe("a");
    expect(readyDevice()).toBeUndefined();
  });
  it("labels USB speeds", () => {
    expect(speedLabel("usb3")).toBe("USB 3");
    expect(speedLabel("usb2")).toBe("USB 2.0");
  });
});

describe("nav store", () => {
  it("browse switches view and sets location and filter", () => {
    browse(65537, "/DCIM", "image");
    expect(view()).toBe("browse");
    expect(location()).toEqual({ storage: 65537, path: "/DCIM" });
    expect(categoryFilter()).toBe("image");
  });
});

describe("confirm dialog", () => {
  it("resolves with the user's choice and clears", async () => {
    const p = confirmDialog({ title: "Delete?", body: "This can't be undone", confirm: "Delete", danger: true });
    expect(pendingConfirm()?.title).toBe("Delete?");
    resolveConfirm(true);
    await expect(p).resolves.toBe(true);
    expect(pendingConfirm()).toBeNull();
  });
});
