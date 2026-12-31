import { For, Show, createEffect, createMemo, on } from "solid-js";
import { Camera, FolderOpen, RefreshCw, Upload, Zap } from "lucide-solid";
import TopBar from "../components/TopBar";
import CategoryCard from "../components/CategoryCard";
import RecentTransfers from "../components/RecentTransfers";
import ProgressBar from "../components/ProgressBar";
import { readyDevice, speedLabel } from "../stores/devices";
import { scans, scanKey } from "../stores/scan";
import { browse, openCategory, setView } from "../stores/nav";
import { transfers } from "../stores/transfers";
import { CATEGORIES } from "../lib/categories";
import { api } from "../lib/api";
import { sendToPhone } from "../lib/actions";
import { formatBytes, percent, plural } from "../lib/format";

const CARD_CATEGORIES = CATEGORIES.filter((c) => c.id !== "other");

export default function Home() {
  const dev = readyDevice;
  const primary = () => dev()?.storages?.[0];
  const scan = createMemo(() => {
    const d = dev(), s = primary();
    return d && s ? scans()[scanKey(d.id, s.id)] : undefined;
  });
  const totals = () => (scan()?.totals ?? {}) as Record<string, { count: number; bytes: number } | undefined>;

  // Scan the primary storage once per device so the category cards have numbers.
  createEffect(on(() => (dev() && primary() ? scanKey(dev()!.id, primary()!.id) : ""), (key) => {
    if (!key || scan()) return;
    api.files.Scan(dev()!.id, primary()!.id).catch(() => {});
  }));

  const rescan = () => {
    const d = dev(), s = primary();
    if (d && s) api.files.Scan(d.id, s.id).catch(() => {});
  };

  const sendFiles = async () => {
    const d = dev(), s = primary();
    if (!d || !s) return;
    const files = (await api.system.ChooseFiles()) ?? [];
    await sendToPhone(d.id, s.id, "/Download", files);
  };

  return (
    <>
      <TopBar title="Home">
        <button class="btn primary" onClick={sendFiles}><Upload size={15} /> Send files to phone</button>
      </TopBar>
      <div class="content home">
        <div class="home-hello">
          <div>
            <h2>{dev()?.name || dev()?.model}</h2>
            <p class="muted">{`${dev()?.manufacturer || dev()?.name || dev()?.model} · ${speedLabel(dev()?.speed ?? "")}`}</p>
          </div>
          <div class="home-scan muted small">
            <Show when={scan() && !scan()!.done} fallback={
              <Show when={scan()?.done}>
                <span>{plural(scan()!.files, "file")} indexed</span>
                <button class="icon-btn" title="Count again" onClick={rescan}><RefreshCw size={14} /></button>
              </Show>
            }>
              <span>Counting files… {scan()!.files.toLocaleString("en-US")}</span>
            </Show>
          </div>
        </div>

        <Show when={dev()?.message}>
          <div class="tip"><Zap size={15} /><span>{dev()!.message}</span></div>
        </Show>

        <div class="catgrid">
          <For each={CARD_CATEGORIES}>
            {(c) => (
              <CategoryCard
                id={c.id} label={c.label} icon={c.icon}
                count={totals()[c.id]?.count ?? 0} bytes={totals()[c.id]?.bytes ?? 0}
                loading={!scan()?.done}
                onOpen={() => primary() && openCategory(primary()!.id, c.id)}
              />
            )}
          </For>
        </div>

        <div class="home-cols">
          <section>
            <div class="section-title">Storage</div>
            <div class="storages">
              <For each={dev()?.storages ?? []}>
                {(s) => (
                  <div class="card storage-card">
                    <div class="storage-head">
                      <strong class="ellipsis">{s.name}</strong>
                      <button class="btn sm" onClick={() => browse(s.id, "/")}><FolderOpen size={13} /> Open</button>
                    </div>
                    <ProgressBar value={percent(s.capacity - s.free, s.capacity)} />
                    <div class="storage-foot muted small">
                      <span>{formatBytes(s.capacity - s.free)} used</span>
                      <span>{formatBytes(s.free)} free of {formatBytes(s.capacity)}</span>
                    </div>
                  </div>
                )}
              </For>
            </div>
            <div class="section-title quick-title">Quick actions</div>
            <div class="quick">
              <button class="card quick-btn" onClick={sendFiles}><Upload size={18} /><span>Send files to phone</span></button>
              <button class="card quick-btn" onClick={() => primary() && browse(primary()!.id, "/DCIM/Camera")}><Camera size={18} /><span>Open DCIM/Camera</span></button>
            </div>
          </section>
          <section>
            <div class="section-title">Recent transfers <a onClick={() => setView("transfers")}>See all</a></div>
            <div class="card">
              <RecentTransfers items={transfers.history().slice(0, 5)} onOpen={() => setView("transfers")} />
            </div>
          </section>
        </div>
      </div>
    </>
  );
}
