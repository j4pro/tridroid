import { createTransfers } from "./transfers";
import type { Snapshot } from "./types";

const snap = (id: string, state: string, speed = 0, done = 0): Snapshot => ({
  id, state, speedBps: speed, bytesDone: done, bytesTotal: 100, filesDone: 0, filesTotal: 1, etaSeconds: -1,
  title: id, reason: "", current: "", createdAt: "", spec: { deviceId: "d", storageId: 1, direction: "download", sources: [], destDir: "", conflict: "keepBoth" },
} as unknown as Snapshot);

test("apply replaces jobs by id and totalSpeed sums running jobs", () => {
  const t = createTransfers();
  t.apply([snap("a", "running", 10e6), snap("b", "running", 5e6), snap("c", "paused", 0)]);
  expect(t.jobs().length).toBe(3);
  expect(t.totalSpeed()).toBe(15e6);
  t.apply([snap("a", "running", 20e6, 50)]);
  expect(t.jobs().map((j) => j.id)).toEqual(["a"]);
  expect(t.jobs()[0].bytesDone).toBe(50);
  expect(t.totalSpeed()).toBe(20e6);
});

test("counts running and attention-needing jobs", () => {
  const t = createTransfers();
  t.apply([snap("a", "running"), snap("b", "queued"), snap("c", "failed"), snap("d", "paused")]);
  expect(t.activeCount()).toBe(2);
  expect(t.failedCount()).toBe(1);
});
