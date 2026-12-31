import { Events } from "@wailsio/runtime";
import * as files from "../../bindings/github.com/tridroid/tridroid/internal/app/filesservice";
import * as transfers from "../../bindings/github.com/tridroid/tridroid/internal/app/transferservice";
import * as devices from "../../bindings/github.com/tridroid/tridroid/internal/app/deviceservice";
import * as settings from "../../bindings/github.com/tridroid/tridroid/internal/app/settingsservice";
import * as system from "../../bindings/github.com/tridroid/tridroid/systemservice";

export const api = { files, transfers, devices, settings, system };

export const EV = {
  devices: "devices:changed",
  transfers: "transfers:changed",
  files: "files:changed",
  scan: "scan:progress",
  history: "history:changed",
} as const;

/** Subscribes to a backend event; returns an unsubscribe function. */
export function on<T>(name: string, fn: (data: T) => void): () => void {
  return Events.On(name as never, (ev: { data: unknown }) => fn(ev.data as T));
}

/** Turns a rejected binding call into a readable message. */
export function errorMessage(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  if (e && typeof e === "object" && "message" in e) return String((e as { message: unknown }).message);
  return "Something went wrong";
}
