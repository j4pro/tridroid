import { describe, it, expect } from "vitest";
import { createRoot } from "solid-js";
import { sortEntries, filterEntries, createBrowser } from "./browser";
import type { Entry } from "./types";

const e = (name: string, isDir: boolean, size = 0, modified = "2026-01-01T00:00:00Z", category = isDir ? "folder" : "other") =>
  ({ name, isDir, size, modified, category, path: "/" + name }) as unknown as Entry;

describe("browser store helpers", () => {
  it("sorts folders first, then by size descending", () => {
    const out = sortEntries([e("small.txt", false, 10), e("Zed", true), e("big.mp4", false, 900), e("alpha", true)], { key: "size", dir: "desc" });
    expect(out.map((x) => x.name)).toEqual(["alpha", "Zed", "big.mp4", "small.txt"]);
  });
  it("sorts names naturally and case-insensitively", () => {
    const out = sortEntries([e("img10.jpg", false), e("IMG2.jpg", false), e("img1.jpg", false)], { key: "name", dir: "asc" });
    expect(out.map((x) => x.name)).toEqual(["img1.jpg", "IMG2.jpg", "img10.jpg"]);
  });
  it("filters by case-insensitive substring and by category", () => {
    const list = [e("Holiday.JPG", false, 1, undefined, "image"), e("notes.txt", false, 1, undefined, "document"), e("Holidays", true)];
    expect(filterEntries(list, "holi", null).map((x) => x.name)).toEqual(["Holiday.JPG", "Holidays"]);
    expect(filterEntries(list, "", "image").map((x) => x.name)).toEqual(["Holiday.JPG", "Holidays"]);
  });
});

describe("browser navigation", () => {
  it("keeps back/forward history and goes up", async () => {
    await createRoot(async (dispose) => {
      const b = createBrowser({ list: async () => [] });
      await b.open("d", 1, "/");
      await b.open("d", 1, "/DCIM");
      await b.open("d", 1, "/DCIM/Camera");
      expect(b.path()).toBe("/DCIM/Camera");
      await b.back();
      expect(b.path()).toBe("/DCIM");
      expect(b.canForward()).toBe(true);
      await b.forward();
      expect(b.path()).toBe("/DCIM/Camera");
      await b.up();
      expect(b.path()).toBe("/DCIM");
      expect(b.canForward()).toBe(false);
      dispose();
    });
  });
  it("surfaces list errors instead of throwing", async () => {
    await createRoot(async (dispose) => {
      const b = createBrowser({ list: async () => { throw new Error("Unlock your phone to continue"); } });
      await b.open("d", 1, "/");
      expect(b.error()).toBe("Unlock your phone to continue");
      expect(b.entries()).toEqual([]);
      dispose();
    });
  });
});

import { uniqueName } from "./browser";
describe("uniqueName", () => {
  it("adds the next free number, ignoring case", () => {
    expect(uniqueName(["new folder", "New folder 2"], "New folder")).toBe("New folder 3");
    expect(uniqueName([], "New folder")).toBe("New folder");
  });
});

import { decidePaste, COPY_UNSUPPORTED } from "./browser";
describe("decidePaste", () => {
  const here = { dev: "d", storage: 1, path: "/Download" };
  it("moves cut phone files into the current folder", () => {
    expect(decidePaste({ mode: "cut", dev: "d", storage: 1, paths: ["/DCIM/a.jpg"] }, [], here)).toEqual({ kind: "move", paths: ["/DCIM/a.jpg"] });
  });
  it("uploads files copied in Finder", () => {
    expect(decidePaste(null, ["/Users/me/a.pdf"], here)).toEqual({ kind: "upload", files: ["/Users/me/a.pdf"] });
  });
  it("explains that phone-to-phone copy is not possible", () => {
    expect(COPY_UNSUPPORTED).toBe("Copying within the phone isn't supported over MTP — use Cut to move");
    expect(decidePaste({ mode: "copy", dev: "d", storage: 1, paths: ["/a"] }, [], here)).toEqual({ kind: "unsupported", message: COPY_UNSUPPORTED });
  });
  it("refuses moves between storages and does nothing when empty", () => {
    expect(decidePaste({ mode: "cut", dev: "d", storage: 2, paths: ["/a"] }, [], here).kind).toBe("unsupported");
    expect(decidePaste(null, [], here)).toEqual({ kind: "none" });
  });
});
