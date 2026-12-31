import { createMemo, createSignal } from "solid-js";
import type { Snapshot } from "./types";

export function createTransfers() {
  const [jobs, setJobs] = createSignal<Snapshot[]>([]);
  const [history, setHistory] = createSignal<Snapshot[]>([]);
  const totalSpeed = createMemo(() => jobs().reduce((sum, j) => sum + (j.state === "running" ? j.speedBps : 0), 0));
  const activeCount = createMemo(() => jobs().filter((j) => j.state === "running" || j.state === "queued").length);
  const failedCount = createMemo(() => jobs().filter((j) => j.state === "failed").length);
  return {
    jobs,
    history,
    totalSpeed,
    activeCount,
    failedCount,
    apply: (snaps: Snapshot[] | null) => setJobs(snaps ?? []),
    setHistory: (h: Snapshot[] | null) => setHistory(h ?? []),
  };
}

export const transfers = createTransfers();
