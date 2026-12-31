import { describe, it, expect, vi, beforeEach } from "vitest";

const calls: Record<string, any[]> = { Upload: [], Download: [] };
let conflicts: string[] = [];
vi.mock("./api", () => ({
  api: {
    transfers: {
      Conflicts: vi.fn(() => Promise.resolve(conflicts)),
      Upload: vi.fn((s: unknown) => { calls.Upload.push(s); return Promise.resolve("job"); }),
      Download: vi.fn((s: unknown) => { calls.Download.push(s); return Promise.resolve("job"); }),
    },
  },
  errorMessage: (e: unknown) => String(e),
}));

import { sendToPhone, saveToMac } from "./actions";
import { pendingConflict, resolveConflict } from "../stores/ui";

beforeEach(() => { calls.Upload = []; calls.Download = []; conflicts = []; });

describe("transfer actions", () => {
  it("uploads straight away when nothing clashes", async () => {
    await sendToPhone("d1", 65537, "/Download", ["/Users/me/a.jpg"]);
    expect(calls.Upload).toHaveLength(1);
    expect(calls.Upload[0]).toMatchObject({ deviceId: "d1", storageId: 65537, destDir: "/Download", sources: ["/Users/me/a.jpg"], direction: "upload" });
  });

  it("asks about clashes and uses the chosen policy", async () => {
    conflicts = ["a.jpg"];
    const p = sendToPhone("d1", 65537, "/Download", ["/Users/me/a.jpg"]);
    await vi.waitFor(() => expect(pendingConflict()?.names).toEqual(["a.jpg"]));
    resolveConflict("replace");
    await p;
    expect(calls.Upload[0].conflict).toBe("replace");
  });

  it("does nothing when the clash dialog is dismissed", async () => {
    conflicts = ["a.jpg"];
    const p = saveToMac("d1", 65537, ["/DCIM/a.jpg"]);
    await vi.waitFor(() => expect(pendingConflict()).not.toBeNull());
    resolveConflict(null);
    expect(await p).toBe(false);
    expect(calls.Download).toHaveLength(0);
  });
});
