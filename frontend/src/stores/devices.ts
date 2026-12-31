import { createMemo, createSignal } from "solid-js";
import type { Device } from "./types";

const [devices, setDevices] = createSignal<Device[]>([]);
const [selectedId, setSelectedId] = createSignal<string | null>(null);

export { devices, setDevices };

/** The device the UI is working with: the selected one if present, else the first ready one, else the first. */
export const activeDevice = createMemo<Device | undefined>(() => {
  const ds = devices();
  return ds.find((d) => d.id === selectedId()) ?? ds.find((d) => d.state === "ready") ?? ds[0];
});

export const readyDevice = createMemo(() => {
  const d = activeDevice();
  return d && d.state === "ready" ? d : undefined;
});

export const selectDevice = (id: string) => setSelectedId(id);

export function speedLabel(speed: string): string {
  return speed === "usb3" ? "USB 3" : speed === "usb2" ? "USB 2.0" : speed === "usb1" ? "USB 1.1" : "USB";
}
