import { For, Show, createSignal, onCleanup } from "solid-js";
import { ArrowDownUp, History as HistoryIcon, Pause, Play, Trash2 } from "lucide-solid";
import TopBar from "../components/TopBar";
import JobRow from "../components/JobRow";
import EmptyState from "../components/EmptyState";
import HistoryList from "../components/HistoryList";
import { transfers } from "../stores/transfers";
import { api, errorMessage } from "../lib/api";
import { refreshHistory } from "../lib/wire";
import { transfersTab, setTransfersTab } from "../stores/nav";
import { confirmDialog, toast } from "../stores/ui";
import { formatSpeed, plural } from "../lib/format";
import type { Snapshot } from "../stores/types";

const call = (p: Promise<unknown>) => p.catch((e) => toast(errorMessage(e), "error"));

function reveal(j: Snapshot) {
  const dir = j.spec.destDir;
  const srcs = j.spec.sources ?? [];
  if (srcs.length === 1) {
    const name = srcs[0].split("/").filter(Boolean).pop() ?? "";
    api.system.Reveal(`${dir.replace(/\/$/, "")}/${name}`).catch(() => api.system.OpenFolder(dir));
  } else {
    call(api.system.OpenFolder(dir));
  }
}

export default function Transfers() {
  const tab = transfersTab;
  const setTab = setTransfersTab;
  const [dragId, setDragId] = createSignal<string | null>(null);
  const [overIndex, setOverIndex] = createSignal(-1);

  const handlers = {
    onPause: (id: string) => call(api.transfers.Pause(id)),
    onResume: (id: string) => call(api.transfers.Resume(id)),
    onCancel: (id: string) => call(api.transfers.Cancel(id)),
    onRetry: (id: string) => call(api.transfers.Retry(id)),
    onReveal: reveal,
  };
  const anyRunning = () => transfers.jobs().some((j) => j.state === "running" || j.state === "queued");
  const anyPaused = () => transfers.jobs().some((j) => j.state === "paused");

  // Pointer-driven reordering: grab the handle, hover a row, release.
  const endDrag = () => {
    const id = dragId(), to = overIndex();
    setDragId(null);
    setOverIndex(-1);
    if (id && to >= 0 && transfers.jobs()[to]?.id !== id) call(api.transfers.MoveTo(id, to));
  };
  window.addEventListener("mouseup", endDrag);
  onCleanup(() => window.removeEventListener("mouseup", endDrag));

  const clearHistory = async () => {
    if (!(await confirmDialog({ title: "Clear transfer history?", body: "Finished transfers are removed from this list. Your files stay where they are.", confirm: "Clear" }))) return;
    await call(api.transfers.ClearHistory());
    refreshHistory();
  };

  return (
    <>
      <TopBar title="Transfers">
        <Show when={transfers.totalSpeed() > 0}>
          <span class="badge accent speed-badge">{formatSpeed(transfers.totalSpeed())}</span>
        </Show>
        <Show when={tab() === "active"} fallback={
          <button class="btn" disabled={transfers.history().length === 0} onClick={clearHistory}><Trash2 size={14} /> Clear history</button>
        }>
          <Show when={anyRunning()} fallback={
            <button class="btn" disabled={!anyPaused()} onClick={() => call(api.transfers.ResumeAll())}><Play size={14} /> Resume all</button>
          }>
            <button class="btn" onClick={() => call(api.transfers.PauseAll())}><Pause size={14} /> Pause all</button>
          </Show>
        </Show>
      </TopBar>
      <div class="tabs">
        <button classList={{ on: tab() === "active" }} onClick={() => setTab("active")}>
          Active <Show when={transfers.jobs().length > 0}><span class="tab-count">{transfers.jobs().length}</span></Show>
        </button>
        <button classList={{ on: tab() === "history" }} onClick={() => setTab("history")}>History</button>
      </div>
      <div class="content jobs" classList={{ dragging: !!dragId() }}>
        <Show when={tab() === "active"}>
          <Show when={transfers.jobs().length > 0} fallback={
            <EmptyState icon={<ArrowDownUp size={24} />} title="No transfers running" body="Download from Browse, drop files from Finder onto a folder, or drag files out of TriDroid into Finder." />
          }>
            <p class="muted small jobs-summary">
              {plural(transfers.activeCount(), "transfer")} in the queue{transfers.failedCount() ? ` · ${transfers.failedCount()} failed` : ""}
            </p>
            <For each={transfers.jobs()}>
              {(j, i) => (
                <div class="job-slot" classList={{ over: overIndex() === i() && dragId() !== j.id, lifted: dragId() === j.id }}
                  onMouseEnter={() => dragId() && setOverIndex(i())}>
                  <JobRow job={j} {...handlers}
                    dragHandle={j.state === "queued" || j.state === "paused" || j.state === "running"
                      ? { onMouseDown: (e: MouseEvent) => { e.preventDefault(); setDragId(j.id); setOverIndex(i()); } }
                      : undefined} />
                </div>
              )}
            </For>
          </Show>
        </Show>
        <Show when={tab() === "history"}>
          <Show when={transfers.history().length > 0} fallback={<EmptyState icon={<HistoryIcon size={24} />} title="No history yet" body="Finished and canceled transfers are listed here." />}>
            <HistoryList items={transfers.history()} />
          </Show>
        </Show>
      </div>
    </>
  );
}
