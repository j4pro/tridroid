import { createSignal } from "solid-js";
import type { Settings } from "./types";

const defaults = {
  theme: "system", downloadDir: "", conflict: "keepBoth", maxActive: 3, chunkMiB: 32,
  releaseClaimers: true, notify: true, showHidden: false, view: "list", favorites: [],
} as unknown as Settings;

const [settings, setSettingsSignal] = createSignal<Settings>(defaults);
export { settings };

export function applySettings(s: Settings) {
  setSettingsSignal(s);
  const root = document.documentElement;
  if (s.theme === "light" || s.theme === "dark") root.dataset.theme = s.theme;
  else delete root.dataset.theme;
}
