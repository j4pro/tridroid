import { For, Show } from "solid-js";
import { ArrowDownUp, FolderOpen, HardDrive, House, MemoryStick, Settings as SettingsIcon, Smartphone, Star } from "lucide-solid";
import { devices, activeDevice, selectDevice, speedLabel } from "../stores/devices";
import { view, setView, browse, location, type View } from "../stores/nav";
import { transfers } from "../stores/transfers";
import { settings } from "../stores/settings";
import { formatBytes } from "../lib/format";

const NAV: { id: View; label: string; icon: typeof House }[] = [
  { id: "home", label: "Home", icon: House },
  { id: "browse", label: "Browse", icon: FolderOpen },
  { id: "transfers", label: "Transfers", icon: ArrowDownUp },
  { id: "settings", label: "Settings", icon: SettingsIcon },
];

export default function Sidebar() {
  const dev = activeDevice;
  const ready = () => dev()?.state === "ready";
  const favorites = () => (settings().favorites ?? []).filter((f) => f.dev === dev()?.id);

  return (
    <aside class="sidebar">
      <div class="sb-head drag">
        <div class="logo" aria-hidden="true"><span /><span /><span /></div>
        <span class="wordmark">TriDroid</span>
      </div>

      <div class="sb-device" classList={{ offline: !ready() }}>
        <div class="sb-device-icon"><Smartphone size={18} /></div>
        <div class="sb-device-text">
          <strong class="ellipsis">{dev()?.name || dev()?.model || "No phone"}</strong>
          <span class="ellipsis">
            {dev() ? (ready() ? speedLabel(dev()!.speed) : stateLabel(dev()!.state)) : "Plug in over USB"}
          </span>
        </div>
        <span class="sb-dot" classList={{ on: ready(), warn: !!dev() && !ready() }} />
      </div>

      <Show when={devices().length > 1}>
        <select class="sb-switch" value={dev()?.id} onChange={(e) => selectDevice(e.currentTarget.value)} aria-label="Phone">
          <For each={devices()}>{(d) => <option value={d.id}>{d.name || d.model}</option>}</For>
        </select>
      </Show>

      <nav class="sb-nav">
        <For each={NAV}>
          {(n) => (
            <button class="sb-item" classList={{ active: view() === n.id || (n.id === "home" && view() === "category") }} onClick={() => setView(n.id)}>
              <n.icon size={17} />
              <span>{n.label}</span>
              <Show when={n.id === "transfers" && (transfers.activeCount() > 0 || transfers.failedCount() > 0)}>
                <span class="sb-badge" classList={{ failed: transfers.failedCount() > 0 && transfers.activeCount() === 0 }}>
                  {transfers.activeCount() || transfers.failedCount()}
                </span>
              </Show>
            </button>
          )}
        </For>
      </nav>

      <Show when={ready() && (dev()?.storages?.length ?? 0) > 0}>
        <div class="sb-section">Storage</div>
        <For each={dev()!.storages ?? []}>
          {(s) => (
            <button
              class="sb-item"
              classList={{ active: view() === "browse" && location()?.storage === s.id && location()?.path === "/" }}
              onClick={() => browse(s.id, "/")}
            >
              {s.removable ? <MemoryStick size={17} /> : <HardDrive size={17} />}
              <span class="ellipsis">{s.name}</span>
              <span class="sb-meta">{formatBytes(s.free)}</span>
            </button>
          )}
        </For>
      </Show>

      <Show when={ready() && favorites().length > 0}>
        <div class="sb-section">Favorites</div>
        <For each={favorites()}>
          {(f) => (
            <button class="sb-item" onClick={() => browse(f.storage, f.path)} title={f.path}>
              <Star size={16} />
              <span class="ellipsis">{f.name}</span>
            </button>
          )}
        </For>
      </Show>
    </aside>
  );
}

function stateLabel(s: string): string {
  switch (s) {
    case "locked": return "Locked";
    case "charging-only": return "Charging only";
    case "busy": return "In use by another app";
    case "connecting": return "Connecting…";
    default: return "Needs attention";
  }
}
