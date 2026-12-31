import { api, on, EV, errorMessage } from "./api";
import { setDevices } from "../stores/devices";
import { transfers } from "../stores/transfers";
import { applySettings } from "../stores/settings";
import { applyScan } from "../stores/scan";
import { toast } from "../stores/ui";
import type { Device, Snapshot, ScanResult } from "../stores/types";

/** Loads initial state and subscribes to backend events. */
export async function wire() {
  on<Device[]>(EV.devices, (ds) => setDevices(ds ?? []));
  on<Snapshot[]>(EV.transfers, (s) => {
    const before = new Set(transfers.jobs().map((j) => j.id));
    transfers.apply(s);
    const now = new Set((s ?? []).map((j) => j.id));
    if ([...before].some((id) => !now.has(id))) refreshHistory();
  });
  on<ScanResult>(EV.scan, applyScan);
  // Sent whenever a transfer finishes, even one too quick to ever show up as active.
  on<string>(EV.history, () => refreshHistory());
  try {
    const [ds, jobs, st] = await Promise.all([api.devices.List(), api.transfers.Jobs(), api.settings.Get()]);
    setDevices(ds ?? []);
    transfers.apply(jobs);
    applySettings(st);
    refreshHistory();
  } catch (e) {
    toast(errorMessage(e), "error");
  }
}

export async function refreshHistory() {
  try {
    transfers.setHistory(await api.transfers.History());
  } catch {
    /* ignore */
  }
}
