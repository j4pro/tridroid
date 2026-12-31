import { Show, type JSX } from "solid-js";
import { ArrowDownToLine, ArrowUpFromLine, FolderSearch, GripVertical, Pause, Play, RotateCcw, X } from "lucide-solid";
import type { Snapshot } from "../stores/types";
import ProgressBar from "./ProgressBar";
import { formatBytes, formatDate, formatETA, formatSpeed, percent, plural } from "../lib/format";

export type JobHandlers = {
  onPause: (id: string) => void;
  onResume: (id: string) => void;
  onCancel: (id: string) => void;
  onRetry: (id: string) => void;
  onReveal: (job: Snapshot) => void;
};

function statusLine(j: Snapshot): string {
  const amount = `${formatBytes(j.bytesDone)} of ${formatBytes(j.bytesTotal)}`;
  switch (j.state) {
    case "running":
      return j.speedBps > 0 ? `${amount} · ${formatSpeed(j.speedBps)} · ${formatETA(j.etaSeconds)} left` : `${amount} · Starting…`;
    case "queued": return `Waiting · ${formatBytes(j.bytesTotal)}`;
    case "paused": return amount;
    case "failed": return j.reason || "Failed";
    case "canceled": return j.reason || "Canceled";
    case "completed":
      return `${formatBytes(j.bytesTotal)} · ${plural(j.filesTotal, "file")}${j.finishedAt ? ` · ${formatDate(j.finishedAt)}` : ""}`;
    default: return amount;
  }
}

const STATE_LABEL: Record<string, string> = { paused: "Paused", queued: "Queued", failed: "Failed", canceled: "Canceled", completed: "Done" };

export default function JobRow(props: JobHandlers & { job: Snapshot; dragHandle?: JSX.HTMLAttributes<HTMLSpanElement> }) {
  const j = () => props.job;
  const up = () => j().spec?.direction === "upload";
  const live = () => j().state === "running" || j().state === "queued" || j().state === "paused";
  return (
    <div class="job" classList={{ [`job-${j().state}`]: true }}>
      <Show when={props.dragHandle}>
        <span class="job-grip" title="Drag to reorder" {...props.dragHandle}><GripVertical size={14} /></span>
      </Show>
      <span class="job-icon" classList={{ up: up() }}>{up() ? <ArrowUpFromLine size={16} /> : <ArrowDownToLine size={16} />}</span>
      <div class="job-main">
        <div class="job-top">
          <strong class="ellipsis">{j().title}</strong>
          <Show when={STATE_LABEL[j().state]}>
            <span class={`badge ${j().state === "failed" ? "rose" : j().state === "paused" ? "amber" : ""}`}>{STATE_LABEL[j().state]}</span>
          </Show>
        </div>
        <Show when={j().state !== "completed" && j().state !== "canceled"}>
          <ProgressBar value={percent(j().bytesDone, j().bytesTotal)} state={j().state} indeterminate={j().state === "running" && j().bytesTotal === 0} />
        </Show>
        <div class="job-bottom">
          <span class="muted small" classList={{ "job-reason": j().state === "failed" }}>{statusLine(j())}</span>
          <Show when={j().state === "running" && j().current}>
            <span class="faint small ellipsis job-current">{j().current}</span>
          </Show>
        </div>
      </div>
      <div class="job-actions">
        <Show when={j().state === "running" || j().state === "queued"}>
          <button class="icon-btn" aria-label="Pause" title="Pause" onClick={() => props.onPause(j().id)}><Pause size={15} /></button>
        </Show>
        <Show when={j().state === "paused"}>
          <button class="icon-btn" aria-label="Resume" title="Resume" onClick={() => props.onResume(j().id)}><Play size={15} /></button>
        </Show>
        <Show when={j().state === "failed"}>
          <button class="btn sm" aria-label="Retry" onClick={() => props.onRetry(j().id)}><RotateCcw size={13} /> Retry</button>
        </Show>
        <Show when={j().state === "completed" && !up()}>
          <button class="icon-btn" aria-label="Show in Finder" title="Show in Finder" onClick={() => props.onReveal(j())}><FolderSearch size={15} /></button>
        </Show>
        <Show when={live() || j().state === "failed"}>
          <button class="icon-btn" aria-label="Cancel" title="Cancel" onClick={() => props.onCancel(j().id)}><X size={15} /></button>
        </Show>
      </div>
    </div>
  );
}
