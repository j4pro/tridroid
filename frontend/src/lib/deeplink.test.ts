import { describe, it, expect } from "vitest";
import { applyStartParams } from "./deeplink";
import { view, categoryPage, location, transfersTab } from "../stores/nav";

describe("start parameters", () => {
  it("opens a view, a category, a folder or the history tab", () => {
    applyStartParams("?view=category&cat=video&storage=65537");
    expect(view()).toBe("category");
    expect(categoryPage()).toEqual({ storage: 65537, category: "video" });
    applyStartParams("?view=browse&storage=65537&path=/DCIM/Camera");
    expect(view()).toBe("browse");
    expect(location()).toEqual({ storage: 65537, path: "/DCIM/Camera" });
    applyStartParams("?view=transfers&tab=history");
    expect(view()).toBe("transfers");
    expect(transfersTab()).toBe("history");
  });
  it("ignores unknown views and empty input", () => {
    applyStartParams("?view=settings");
    applyStartParams("?view=nope");
    applyStartParams("");
    expect(view()).toBe("settings");
  });
});
