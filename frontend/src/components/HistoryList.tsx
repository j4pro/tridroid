import { For, Show, createSignal } from "solid-js";
import { ArrowDownToLine, ArrowUpFromLine, CircleAlert, FolderSearch, Smartphone } from "lucide-solid";
import type { FileRecord, Snapshot } from "../stores/types";
import { api, errorMessage } from "../lib/api";
import { browse } from "../stores/nav";
import { toast } from "../stores/ui";
import { EntryIcon } from "../lib/icons";
import { formatBytes, formatDate, plural } from "../lib/format";

const PREVIEW_FILES = 20;

function categoryOf(name: string): string {
  const ext = name.split(".").pop()?.toLowerCase() ?? "";
  if (["jpg", "jpeg", "png", "gif", "heic", "webp", "dng"].includes(ext)) return "image";
  if (["mp4", "mov", "mkv", "3gp", "webm"].includes(ext)) return "video";
  if (["mp3", "m4a", "flac", "wav", "ogg", "aac", "opus"].includes(ext)) return "audio";
  if (["pdf", "doc", "docx", "txt", "xls", "xlsx", "ppt", "pptx", "md"].includes(ext)) return "document";
  if (ext === "apk") return "apk";
  if (["zip", "rar", "7z", "tar", "gz"].includes(ext)) return "archive";
  return "other";
}

function dirOf(p: string) {
  const i = p.lastIndexOf("/");
  return i <= 0 ? "/" : p.slice(0, i);
}

function status(f: FileRecord): string {
  if (f.skipped) return "Already there — skipped";
  if (f.state === "completed") return formatBytes(f.size);
  return "Not transferred";
}

function Group(props: { job: Snapshot }) {
  const [all, setAll] = createSignal(false);
  const j = () => props.job;
  const up = () => j().spec?.direction === "upload";
  const files = () => j().files ?? [];
  const shown = () => (all() ? files() : files().slice(0, PREVIEW_FILES));

  const showFile = (f: FileRecord) => {
    if (up()) browse(j().spec.storageId, dirOf(f.path));
    else api.system.Reveal(f.path).catch((e) => toast(errorMessage(e), "error"));
  };

  return (
    <section class="hgroup card">
      <header class="hgroup-head">
        <span class="job-icon" classList={{ up: up() }}>{up() ? <ArrowUpFromLine size={15} /> : <ArrowDownToLine size={15} />}</span>
        <div class="hgroup-text">
          <strong class="ellipsis">{j().title}</strong>
          <span class="muted small">
            {`${up() ? "Sent to phone" : "Saved to Mac"} · ${plural(j().filesTotal, "file")} · ${formatBytes(j().bytesTotal)}`}
            {j().finishedAt ? ` · ${formatDate(j().finishedAt!)}` : ""}
          </span>
        </div>
        <Show when={j().state !== "completed"}>
          <span class="badge rose">{j().state === "canceled" ? "Canceled" : "Failed"}</span>
        </Show>
      </header>
      <Show when={files().length > 0}>
        <ul class="hfiles">
          <For each={shown()}>
            {(f) => (
              <li data-testid="history-file" classList={{ dim: f.skipped || f.state !== "completed" }}>
                <EntryIcon entry={{ name: f.name, isDir: false, category: categoryOf(f.name) } as never} size={14} />
                <div class="hf-text">
                  <span class="hf-name ellipsis" title={f.path}>{f.name}</span>
                  <span class="hf-dir faint ellipsis">{dirOf(f.path)}</span>
                </div>
                <span class="muted small hf-status">
                  {f.state !== "completed" && !f.skipped ? <CircleAlert size={12} /> : null}
                  {status(f)}
                </span>
                <Show when={f.state === "completed"}>
                  <button class="icon-btn" aria-label={up() ? `Show ${f.name} on the phone` : `Show ${f.name} in Finder`}
                    title={up() ? "Show on the phone" : "Show in Finder"} onClick={() => showFile(f)}>
                    {up() ? <Smartphone size={14} /> : <FolderSearch size={14} />}
                  </button>
                </Show>
              </li>
            )}
          </For>
        </ul>
        <Show when={!all() && files().length > PREVIEW_FILES}>
          <button class="dock-more" onClick={() => setAll(true)}>{`Show all ${files().length} files`}</button>
        </Show>
      </Show>
    </section>
  );
}

/** Finished transfers, each with every file it moved. */
export default function HistoryList(props: { items: Snapshot[] }) {
  return <div class="hlist"><For each={props.items}>{(j) => <Group job={j} />}</For></div>;
}
