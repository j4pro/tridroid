import { createSignal } from "solid-js";
import type { ScanResult } from "./types";

const [scans, setScans] = createSignal<Record<string, ScanResult>>({});
export { scans };

export const scanKey = (dev: string, storage: number) => `${dev}|${storage}`;

export function applyScan(r: ScanResult) {
  setScans((s) => ({ ...s, [scanKey(r.dev, r.storage)]: r }));
}
