import { For, Show, createMemo } from "solid-js";
import { readyDevice } from "../stores/devices";
import { transfers } from "../stores/transfers";
import { scans, scanKey } from "../stores/scan";
import { setView } from "../stores/nav";
import { formatBytes, formatSpeed, percent } from "../lib/format";
import { CATEGORIES } from "../lib/categories";
import StorageGauge from "./StorageGauge";
import ProgressBar from "./ProgressBar";

/** Live summary: storage usage, what's on the phone, what's moving. */
export default function RightPanel() {
  const storage = () => readyDevice()?.storages?.[0];
  const scan = createMemo(() => {
    const d = readyDevice(), s = storage();
    return d && s ? scans()[scanKey(d.id, s.id)] : undefined;
  });
  const bytesOf = (id: string) => (scan()?.totals as Record<string, { bytes: number }> | null | undefined)?.[id]?.bytes ?? 0;
  const used = () => (storage() ? storage()!.capacity - storage()!.free : 0);
  const live = () => transfers.jobs().filter((j) => j.state === "running" || j.state === "paused").slice(0, 4);

  return (
    <aside class="panel">
      <Show when={storage()}>
        {(s) => (
          <section class="panel-card">
            <div class="section-title">{s().name}</div>
            <div class="panel-gauge">
              <StorageGauge capacity={s().capacity} free={s().free} />
              <div class="panel-gauge-text">
                <strong>{formatBytes(used())}</strong>
                <span class="muted">of {formatBytes(s().capacity)} used</span>
              </div>
            </div>
            <Show when={scan()?.totals}>
              <div class="catbars">
                <div class="catbar-track">
                  <For each={CATEGORIES}>
                    {(c) => {
                      const b = () => bytesOf(c.id);
                      return <span class={`cat-${c.id}`} style={{ width: `${percent(b(), s().capacity)}%` }} title={c.label} />;
                    }}
                  </For>
                </div>
                <ul class="catlegend">
                  <For each={CATEGORIES.filter((c) => (bytesOf(c.id)) > 0)}>
                    {(c) => (
                      <li class={`cat-${c.id}`}>
                        <i /> <span>{c.label}</span> <span class="muted">{formatBytes(bytesOf(c.id))}</span>
                      </li>
                    )}
                  </For>
                </ul>
              </div>
            </Show>
          </section>
        )}
      </Show>

      <section class="panel-card">
        <div class="panel-row">
          <div class="section-title">Transfers</div>
          <Show when={transfers.totalSpeed() > 0}>
            <span class="badge accent">{formatSpeed(transfers.totalSpeed())}</span>
          </Show>
        </div>
        <Show when={live().length > 0} fallback={<p class="muted small">Nothing moving right now. Drop files anywhere to send them to your phone.</p>}>
          <For each={live()}>
            {(j) => (
              <button class="panel-job" onClick={() => setView("transfers")}>
                <div class="panel-row">
                  <span class="ellipsis">{j.title}</span>
                  <span class="muted small">{Math.round(percent(j.bytesDone, j.bytesTotal))}%</span>
                </div>
                <ProgressBar value={percent(j.bytesDone, j.bytesTotal)} state={j.state} />
              </button>
            )}
          </For>
        </Show>
      </section>
    </aside>
  );
}
