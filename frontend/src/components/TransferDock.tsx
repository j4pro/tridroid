import { For, Show, createEffect, createSignal, on, onCleanup } from "solid-js";
import { ArrowDownToLine, ArrowUpFromLine, Check, ChevronDown, ChevronUp, Pause, Play, X } from "lucide-solid";
import { transfers } from "../stores/transfers";
import { view, setView } from "../stores/nav";
import { api, errorMessage } from "../lib/api";
import { toast } from "../stores/ui";
import ProgressBar from "./ProgressBar";
import { formatETA, formatSpeed, percent, plural } from "../lib/format";

const DONE_LINGER_MS = 4000;
const MAX_ROWS = 4;

const call = (p: Promise<unknown>) => p.catch((e) => toast(errorMessage(e), "error"));

/**
 * Floating panel in the bottom-right corner that pops up while transfers run. It can be collapsed
 * to a summary bar or closed; closing hides it until another transfer starts.
 */
export default function TransferDock() {
  const [open, setOpen] = createSignal(false);
  const [collapsed, setCollapsed] = createSignal(false);
  const [allDone, setAllDone] = createSignal(false);
  let known = new Set<string>();
  let dismissed = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));

  createEffect(on(transfers.jobs, (jobs) => {
    const ids = new Set(jobs.map((j) => j.id));
    const fresh = [...ids].some((id) => !known.has(id));
    const hadJobs = known.size > 0;
    known = ids;
    if (fresh) {
      clearTimeout(timer);
      dismissed = false;
      setAllDone(false);
      setOpen(true);
    }
    if (jobs.length === 0 && hadJobs && open() && !dismissed) {
      setAllDone(true);
      clearTimeout(timer);
      timer = setTimeout(() => { setOpen(false); setAllDone(false); }, DONE_LINGER_MS);
    }
  }));

  const close = () => { dismissed = true; clearTimeout(timer); setOpen(false); };
  const jobs = () => transfers.jobs();
  const running = () => jobs().filter((j) => j.state === "running" || j.state === "queued");
  const totals = () => jobs().reduce((a, j) => ({ done: a.done + j.bytesDone, total: a.total + j.bytesTotal }), { done: 0, total: 0 });
  const overall = () => percent(totals().done, totals().total);
  const visible = () => open() && view() !== "transfers";

  return (
    <Show when={visible()}>
      <section class="dock" classList={{ collapsed: collapsed() }} role="region" aria-label="Transfers">
        <header class="dock-head">
          <div class="dock-title">
            <Show when={!allDone()} fallback={<><span class="dock-ok"><Check size={13} /></span><strong>All done</strong></>}>
              <strong>{plural(jobs().length, "transfer")}</strong>
              <Show when={transfers.totalSpeed() > 0}><span class="badge accent">{formatSpeed(transfers.totalSpeed())}</span></Show>
            </Show>
          </div>
          <div class="dock-actions">
            <Show when={!allDone()}>
              <Show when={running().length > 0} fallback={
                <button class="icon-btn" aria-label="Resume all" title="Resume all" onClick={() => call(api.transfers.ResumeAll())}><Play size={14} /></button>
              }>
                <button class="icon-btn" aria-label="Pause all" title="Pause all" onClick={() => call(api.transfers.PauseAll())}><Pause size={14} /></button>
              </Show>
              <button class="icon-btn" aria-label={collapsed() ? "Expand" : "Collapse"} title={collapsed() ? "Expand" : "Collapse"} onClick={() => setCollapsed(!collapsed())}>
                {collapsed() ? <ChevronUp size={15} /> : <ChevronDown size={15} />}
              </button>
            </Show>
            <button class="icon-btn" aria-label="Close" title="Close" onClick={close}><X size={15} /></button>
          </div>
        </header>

        <Show when={!allDone() && collapsed()}>
          <div class="dock-summary">
            <ProgressBar value={overall()} state={running().length ? "running" : "paused"} />
          </div>
        </Show>

        <Show when={!allDone() && !collapsed()}>
          <ul class="dock-list">
            <For each={jobs().slice(0, MAX_ROWS)}>
              {(j) => (
                <li class="dock-row">
                  <span class="dock-icon" classList={{ up: j.spec?.direction === "upload" }}>
                    {j.spec?.direction === "upload" ? <ArrowUpFromLine size={13} /> : <ArrowDownToLine size={13} />}
                  </span>
                  <div class="dock-main">
                    <div class="dock-line">
                      <span class="ellipsis dock-name">{j.title}</span>
                      <span class="muted small">{j.state === "paused" ? "Paused" : j.state === "failed" ? "Failed" : j.state === "queued" ? "Waiting" : `${Math.round(percent(j.bytesDone, j.bytesTotal))}%`}</span>
                    </div>
                    <ProgressBar value={percent(j.bytesDone, j.bytesTotal)} state={j.state} />
                    <Show when={j.state === "running" && j.speedBps > 0}>
                      <span class="faint small">{`${formatSpeed(j.speedBps)} · ${formatETA(j.etaSeconds)} left`}</span>
                    </Show>
                  </div>
                  <Show when={j.state === "running" || j.state === "queued"}>
                    <button class="icon-btn" aria-label={`Pause ${j.title}`} title="Pause" onClick={() => call(api.transfers.Pause(j.id))}><Pause size={13} /></button>
                  </Show>
                  <Show when={j.state === "paused"}>
                    <button class="icon-btn" aria-label={`Resume ${j.title}`} title="Resume" onClick={() => call(api.transfers.Resume(j.id))}><Play size={13} /></button>
                  </Show>
                  <button class="icon-btn" aria-label={`Cancel ${j.title}`} title="Cancel" onClick={() => call(api.transfers.Cancel(j.id))}><X size={13} /></button>
                </li>
              )}
            </For>
          </ul>
          <button class="dock-more" onClick={() => setView("transfers")}>
            {jobs().length > MAX_ROWS ? `Show all ${jobs().length} transfers` : "Open Transfers"}
          </button>
        </Show>
      </section>
    </Show>
  );
}
