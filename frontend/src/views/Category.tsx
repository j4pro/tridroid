import { Show, createEffect, createMemo, createSignal, on, onCleanup, onMount } from "solid-js";
import { ArrowLeft, Download, Eye, FolderOpen, HardDriveDownload, LayoutGrid, List, RefreshCw, Search, Trash2, X } from "lucide-solid";
import TopBar from "../components/TopBar";
import FileList from "../components/FileList";
import FileGrid from "../components/FileGrid";
import EmptyState from "../components/EmptyState";
import { createSelection } from "../stores/selection";
import { filterEntries, sortEntries, parentOf, type Sort, type SortKey } from "../stores/browser";
import { readyDevice } from "../stores/devices";
import { browse, categoryPage, setView, view } from "../stores/nav";
import { scans, scanKey } from "../stores/scan";
import { confirmDialog, openMenu, toast, type MenuItem } from "../stores/ui";
import { api, errorMessage } from "../lib/api";
import { saveToMac } from "../lib/actions";
import { CATEGORIES } from "../lib/categories";
import { formatBytes, plural } from "../lib/format";
import type { Entry } from "../stores/types";

const REFRESH_MS = 1000;

function samePaths(a: Entry[], b: Entry[]) {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i].path !== b[i].path || a[i].size !== b[i].size) return false;
  return true;
}
const DRAG_THRESHOLD = 4;

/** Every file of one kind (photos, videos, documents…) from anywhere on the phone, newest first. */
export default function Category() {
  const dev = readyDevice;
  const page = categoryPage;
  const storage = () => page()?.storage ?? dev()?.storages?.[0]?.id ?? 0;
  const cat = createMemo(() => page()?.category ?? "image");
  const label = () => CATEGORIES.find((c) => c.id === cat())?.label ?? "Files";
  // Memos dedupe by value: devices:changed hands us a new device object whenever the phone's info
  // refreshes, and that must not look like a different phone (it would reset the list and scroll).
  const key = createMemo(() => (dev() ? scanKey(dev()!.id, storage()) : ""));
  const scan = () => scans()[key()];

  const [all, setAll] = createSignal<Entry[]>([]);
  const [done, setDone] = createSignal(false);
  const [loaded, setLoaded] = createSignal(false);
  const [query, setQuery] = createSignal("");
  const [sort, setSort] = createSignal<Sort>({ key: "modified", dir: "desc" });
  const [mode, setMode] = createSignal<"list" | "grid">(cat() === "image" || cat() === "video" ? "grid" : "list");
  const entries = createMemo(() => sortEntries(filterEntries(all(), query(), null), sort()));
  const sel = createSelection(() => entries().length);
  const picked = createMemo(() => sel.selected().map((i) => entries()[i]).filter(Boolean) as Entry[]);
  let listApi: { ensureVisible: (i: number) => void; columns?: () => number } | undefined;

  let last = 0;
  let pending: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(pending));
  const load = async () => {
    const d = dev();
    if (!d) return;
    last = Date.now();
    try {
      const r = await api.files.ByCategory(d.id, storage(), cat() as never);
      const next = r.entries ?? [];
      if (!samePaths(all(), next)) setAll(next); // unchanged: keep rows (and thumbnails) as they are
      setDone(r.done);
    } catch (e) {
      toast(errorMessage(e), "error");
    }
    setLoaded(true);
  };
  // Reload when the page changes, and (throttled) as the scan finds more files.
  createEffect(on([key, cat], () => {
    setAll([]);
    setLoaded(false);
    sel.clear();
    setQuery("");
    setMode(cat() === "image" || cat() === "video" ? "grid" : "list");
    if (dev() && !scan()) api.files.Scan(dev()!.id, storage()).catch(() => {});
    load();
  }));
  createEffect(on(scan, (s) => {
    if (!s) return;
    clearTimeout(pending);
    const wait = s.done ? 0 : Math.max(0, REFRESH_MS - (Date.now() - last));
    pending = setTimeout(load, wait);
  }, { defer: true }));

  const paths = (es: Entry[]) => es.map((e) => e.path);
  const open = (e?: Entry) => e && api.files.Open(dev()!.id, storage(), e.path).catch((err) => toast(errorMessage(err), "error"));
  const quickLook = (e?: Entry) => e && api.files.Preview(dev()!.id, storage(), e.path).catch((err) => toast(errorMessage(err), "error"));
  const download = async (es: Entry[], dir = "") => {
    if (es.length && (await saveToMac(dev()!.id, storage(), paths(es), dir))) toast(`Downloading ${es.length === 1 ? `“${es[0].name}”` : plural(es.length, "file")}`);
  };
  const downloadTo = async (es: Entry[]) => {
    const dir = await api.system.ChooseFolder("Download to").catch(() => "");
    if (dir) await download(es, dir);
  };
  const remove = async (es: Entry[]) => {
    if (!es.length) return;
    const ok = await confirmDialog({
      title: es.length === 1 ? `Delete “${es[0].name}”?` : `Delete ${plural(es.length, "file")}?`,
      body: "This can't be undone. Files are removed from your phone right away.",
      confirm: "Delete", danger: true,
    });
    if (!ok) return;
    try {
      await api.files.Delete(dev()!.id, storage(), paths(es));
    } catch (err) {
      toast(errorMessage(err), "error");
    }
    sel.clear();
    load();
  };
  const showInFolder = (e: Entry) => browse(storage(), parentOf(e.path));

  const onRowMouseDown = (i: number, e: MouseEvent) => {
    if (e.button !== 0) {
      if (!sel.isSelected(i)) sel.click(i);
      return;
    }
    if (e.metaKey) sel.toggle(i);
    else if (e.shiftKey) sel.range(i);
    else if (!sel.isSelected(i)) sel.click(i);
    const sx = e.clientX, sy = e.clientY;
    let dragged = false;
    const move = (m: MouseEvent) => {
      if (dragged || Math.hypot(m.clientX - sx, m.clientY - sy) < DRAG_THRESHOLD) return;
      dragged = true;
      cleanup();
      if (picked().length) api.system.StartDragOut(dev()!.id, storage(), paths(picked())).catch((err) => toast(errorMessage(err), "error"));
    };
    const up = () => { cleanup(); if (!dragged && !e.metaKey && !e.shiftKey) sel.click(i); };
    const cleanup = () => { window.removeEventListener("mousemove", move); window.removeEventListener("mouseup", up); };
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", up);
  };

  const onContext = (i: number, e: MouseEvent) => {
    const es = picked().length ? picked() : [entries()[i]];
    const one = es.length === 1 ? es[0] : undefined;
    const items: MenuItem[] = [
      ...(one ? [
        { label: "Open", icon: <FolderOpen size={15} />, action: () => open(one) },
        { label: "Quick Look", icon: <Eye size={15} />, kbd: "Space", action: () => quickLook(one) },
        { label: "Show in folder", icon: <FolderOpen size={15} />, action: () => showInFolder(one) },
        "sep" as const,
      ] : []),
      { label: "Download to Downloads", icon: <Download size={15} />, action: () => download(es) },
      { label: "Download to…", icon: <HardDriveDownload size={15} />, action: () => downloadTo(es) },
      "sep",
      { label: es.length > 1 ? `Delete ${es.length} files` : "Delete", icon: <Trash2 size={15} />, kbd: "⌘⌫", danger: true, action: () => remove(es) },
    ];
    openMenu(e.clientX, e.clientY, items);
  };

  let searchInput: HTMLInputElement | undefined;
  const onKey = (e: KeyboardEvent) => {
    if (view() !== "category" || !dev() || document.querySelector(".scrim, .menu-layer")) return;
    const k = e.key.toLowerCase();
    if (e.metaKey && k === "f") { e.preventDefault(); searchInput?.focus(); return; }
    if ((e.target as HTMLElement)?.tagName === "INPUT") return;
    const cur = () => entries()[sel.cursor()] ?? picked()[0];
    const cols = () => (mode() === "grid" ? listApi?.columns?.() ?? 1 : 1);
    const step = (d: number) => { sel.move(d, e.shiftKey); listApi?.ensureVisible(sel.cursor()); };
    if (e.metaKey && k === "a") { e.preventDefault(); sel.all(); }
    else if (e.metaKey && k === "backspace") { e.preventDefault(); remove(picked()); }
    else if (e.metaKey && k === "r") { e.preventDefault(); api.files.Scan(dev()!.id, storage()).catch(() => {}); }
    else if (e.metaKey) return;
    else if (k === "arrowdown") { e.preventDefault(); step(cols()); }
    else if (k === "arrowup") { e.preventDefault(); step(-cols()); }
    else if (k === "arrowright" && cols() > 1) { e.preventDefault(); step(1); }
    else if (k === "arrowleft" && cols() > 1) { e.preventDefault(); step(-1); }
    else if (k === " ") { e.preventDefault(); quickLook(cur()); }
    else if (k === "enter") { e.preventDefault(); open(cur()); }
    else if (k === "escape") sel.clear();
  };
  onMount(() => window.addEventListener("keydown", onKey));
  onCleanup(() => window.removeEventListener("keydown", onKey));

  const handlers = {
    onRowMouseDown, onOpen: (i: number) => open(entries()[i]), onContext,
    onRename: () => {}, onRenameCancel: () => {}, onBackground: () => sel.clear(),
  };
  const totalBytes = () => all().reduce((n, e) => n + e.size, 0);
  const toggleSort = (k: SortKey) => {
    const s = sort();
    setSort(s.key === k ? { key: k, dir: s.dir === "asc" ? "desc" : "asc" } : { key: k, dir: k === "name" || k === "kind" ? "asc" : "desc" });
  };

  return (
    <>
      <TopBar
        title={<span class="cat-title"><button class="icon-btn" title="Back to Home" aria-label="Back to Home" onClick={() => setView("home")}><ArrowLeft size={16} /></button>{label()}</span>}
      />
      <div class="btoolbar">
        <label class="field search">
          <Search size={14} class="faint" />
          <input ref={searchInput} placeholder={`Search ${label().toLowerCase()}`} value={query()} onInput={(e) => setQuery(e.currentTarget.value)} />
          {query() && <button class="icon-btn tiny" title="Clear" onClick={() => setQuery("")}><X size={12} /></button>}
        </label>
        <span class="muted small">
          {done() ? `${plural(all().length, "file")} · ${formatBytes(totalBytes())}` : `Finding ${label().toLowerCase()}… ${all().length.toLocaleString("en-US")} so far`}
        </span>
        <div class="spacer" />
        <button class="icon-btn" title="Look again (⌘R)" onClick={() => api.files.Scan(dev()!.id, storage()).catch(() => {})}>
          <RefreshCw size={15} classList={{ spin: !done() }} />
        </button>
        <div class="seg" role="group" aria-label="View">
          <button classList={{ on: mode() === "list" }} title="List" onClick={() => setMode("list")}><List size={15} /></button>
          <button classList={{ on: mode() === "grid" }} title="Grid" onClick={() => setMode("grid")}><LayoutGrid size={15} /></button>
        </div>
        <button class="btn primary" disabled={picked().length === 0} onClick={() => download(picked())}>
          <Download size={15} /> Download{picked().length > 1 ? ` ${picked().length}` : ""}
        </button>
      </div>
      <div class="bpane">
        <Show when={entries().length > 0} fallback={
          <Show when={loaded() && done()}>
            <EmptyState icon={<Search size={24} />} title={query() ? `No matches for “${query()}”` : `No ${label().toLowerCase()} on this phone`} />
          </Show>
        }>
          <Show when={mode() === "grid"} fallback={
            <FileList {...handlers} entries={entries()} sel={sel} renaming={null} sort={sort()} onSort={toggleSort} scrollRef={(a) => (listApi = a)} />
          }>
            <FileGrid {...handlers} entries={entries()} sel={sel} renaming={null} dev={dev()!.id} storage={storage()} scrollRef={(a) => (listApi = a)} />
          </Show>
        </Show>
      </div>
      <footer class="bstatus muted">
        <span>{plural(entries().length, "file")}</span>
        <Show when={picked().length > 0}>
          <span>{`· ${picked().length} selected · ${formatBytes(picked().reduce((n, e) => n + e.size, 0))}`}</span>
        </Show>
        <span class="spacer" />
        <Show when={picked().length === 1}><span class="ellipsis">{parentOf(picked()[0].path)}</span></Show>
      </footer>
    </>
  );
}
