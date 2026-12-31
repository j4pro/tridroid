import { Match, Show, Switch, createEffect, createMemo, createSignal, on, onCleanup, onMount, untrack } from "solid-js";
import {
  ClipboardPaste, Copy, Download, Eye, FolderInput, FolderOpen, FolderPlus, HardDriveDownload, Link, Pencil, Scissors, Star, Trash2, Upload,
} from "lucide-solid";
import TopBar from "../components/TopBar";
import Breadcrumbs from "../components/Breadcrumbs";
import BrowserToolbar from "../components/BrowserToolbar";
import FileList from "../components/FileList";
import FileGrid from "../components/FileGrid";
import EmptyState from "../components/EmptyState";
import { createBrowser, decidePaste, uniqueName } from "../stores/browser";
import { createSelection } from "../stores/selection";
import { readyDevice } from "../stores/devices";
import { location, categoryFilter, setCategoryFilter, view } from "../stores/nav";
import { settings, applySettings } from "../stores/settings";
import { confirmDialog, openMenu, toast, type MenuItem } from "../stores/ui";
import { api, on as onEvent, EV, errorMessage } from "../lib/api";
import { saveToMac, sendToPhone } from "../lib/actions";
import { CATEGORIES } from "../lib/categories";
import { formatBytes, plural } from "../lib/format";
import type { Entry, FilesChanged } from "../stores/types";

// One browser for the app so the folder, history and view mode survive switching tabs.
const b = createBrowser({
  list: (d, s, p) => api.files.List(d, s, p),
  reload: (d, s, p) => api.files.Reload(d, s, p),
});
onEvent<FilesChanged>(EV.files, (c) => b.changed(c.dev, c.storage, c.dir));

const DRAG_THRESHOLD = 4;
let handledLoc: ReturnType<typeof location> = null;

export default function Browser() {
  const dev = () => readyDevice();
  const storageId = () => b.loc()?.storage ?? location()?.storage ?? dev()?.storages?.[0]?.id ?? 0;
  const storage = () => dev()?.storages?.find((s) => s.id === storageId());
  const sel = createSelection(() => b.entries().length);
  const picked = createMemo(() => sel.selected().map((i) => b.entries()[i]).filter(Boolean) as Entry[]);
  const [renaming, setRenaming] = createSignal<string | null>(null);
  let searchInput: HTMLInputElement | undefined;
  let listApi: { ensureVisible: (i: number) => void; columns?: () => number } | undefined;

  // Follow navigation requests (sidebar, Home cards, favorites) and a change of phone. devices:changed
  // delivers a new object for the same phone whenever its info refreshes (free space during an
  // upload), so key on the id only — otherwise the browser would jump back to the last requested folder.
  const devId = createMemo(() => dev()?.id);
  createEffect(on(location, (loc) => {
    const id = untrack(devId);
    if (!id || !loc || loc === handledLoc) return;
    handledLoc = loc; // each request is followed once, even if it was made while Browse was hidden
    b.open(id, loc.storage, loc.path);
  }));
  createEffect(on(devId, (id) => {
    if (!id) return;
    const cur = untrack(b.loc);
    if (cur?.dev === id) return; // same phone (back after a reconnect): stay where the user was
    const loc = untrack(location);
    b.open(id, loc?.storage ?? untrack(dev)!.storages?.[0]?.id ?? 0, loc?.path ?? "/");
  }));
  createEffect(() => b.setCategory(categoryFilter()));

  // Keep the selection by path across reloads and re-sorts.
  let lastPaths: string[] = [];
  createEffect(on(b.entries, (list) => {
    const keep = new Set(lastPaths);
    sel.set(list.flatMap((e, i) => (keep.has(e.path) ? [i] : [])));
  }));
  createEffect(() => { lastPaths = picked().map((e) => e.path); });
  createEffect(on(b.path, () => sel.clear(), { defer: true }));

  const here = () => ({ dev: dev()!.id, storage: storageId(), path: b.path() });
  const paths = (es: Entry[]) => es.map((e) => e.path);

  // ---- actions ----
  const openEntry = (e: Entry | undefined) => {
    if (!e) return;
    if (e.isDir) b.open(dev()!.id, storageId(), e.path);
    else api.files.Open(dev()!.id, storageId(), e.path).catch((err) => toast(errorMessage(err), "error"));
  };
  const quickLook = (e: Entry | undefined) => {
    if (e && !e.isDir) api.files.Preview(dev()!.id, storageId(), e.path).catch((err) => toast(errorMessage(err), "error"));
  };
  const download = async (es: Entry[], dir = "") => {
    if (await saveToMac(dev()!.id, storageId(), paths(es), dir)) toast(`Downloading ${es.length === 1 ? `“${es[0].name}”` : plural(es.length, "item")}`);
  };
  const downloadTo = async (es: Entry[]) => {
    const dir = await api.system.ChooseFolder("Download to").catch(() => "");
    if (dir) await download(es, dir);
  };
  const upload = async () => {
    const files = (await api.system.ChooseFiles().catch(() => [])) ?? [];
    await sendToPhone(dev()!.id, storageId(), b.path(), files);
  };
  const remove = async (es: Entry[]) => {
    if (!es.length) return;
    const ok = await confirmDialog({
      title: es.length === 1 ? `Delete “${es[0].name}”?` : `Delete ${plural(es.length, "item")}?`,
      body: "This can't be undone. Items are removed from your phone right away.",
      confirm: "Delete", danger: true,
    });
    if (!ok) return;
    try {
      await api.files.Delete(dev()!.id, storageId(), paths(es));
      sel.clear();
    } catch (err) {
      toast(errorMessage(err), "error");
    }
    b.refresh(false);
  };
  const rename = async (e: Entry, name: string) => {
    setRenaming(null);
    try {
      const out = await api.files.Rename(dev()!.id, storageId(), e.path, name);
      lastPaths = [out.path];
    } catch (err) {
      toast(errorMessage(err), "error");
    }
  };
  const newFolder = async () => {
    const name = uniqueName(b.raw().map((e) => e.name), "New folder");
    try {
      const made = await api.files.Mkdir(dev()!.id, storageId(), b.path(), name);
      lastPaths = [made.path];
      await b.refresh(false);
      setRenaming(made.path);
    } catch (err) {
      toast(errorMessage(err), "error");
    }
  };
  const setClip = (mode: "copy" | "cut", es: Entry[]) => {
    if (!es.length) return;
    b.setClipboard({ mode, dev: dev()!.id, storage: storageId(), paths: paths(es) });
    toast(mode === "cut" ? `${plural(es.length, "item")} ready to move — open a folder and press ⌘V` : `Copied ${plural(es.length, "item")}`);
  };
  const paste = async () => {
    const pb = (await api.system.PasteboardFiles().catch(() => [])) ?? [];
    const act = decidePaste(b.clipboard(), pb, here());
    switch (act.kind) {
      case "move":
        try {
          await api.files.Move(dev()!.id, storageId(), act.paths, b.path());
          b.setClipboard(null);
        } catch (err) {
          toast(errorMessage(err), "error");
        }
        b.refresh(false);
        break;
      case "upload":
        await sendToPhone(dev()!.id, storageId(), b.path(), act.files);
        break;
      case "unsupported":
        toast(act.message);
        break;
    }
  };
  const addFavorite = async (e: Entry) => {
    const s = settings();
    const favs = s.favorites ?? [];
    if (favs.some((f) => f.dev === dev()!.id && f.storage === storageId() && f.path === e.path)) return;
    const next = { ...s, favorites: [...favs, { dev: dev()!.id, storage: storageId(), path: e.path, name: e.name }] };
    try {
      await api.settings.Set(next);
      applySettings(next);
      toast(`Added “${e.name}” to Favorites`);
    } catch (err) {
      toast(errorMessage(err), "error");
    }
  };

  // ---- mouse ----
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
      const es = picked();
      if (es.length) api.system.StartDragOut(dev()!.id, storageId(), paths(es)).catch((err) => toast(errorMessage(err), "error"));
    };
    const up = () => {
      cleanup();
      if (!dragged && !e.metaKey && !e.shiftKey) sel.click(i);
    };
    const cleanup = () => {
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mouseup", up);
    };
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", up);
  };

  const onContext = (i: number, e: MouseEvent) => {
    const es = picked().length ? picked() : [b.entries()[i]];
    const one = es.length === 1 ? es[0] : undefined;
    const items: MenuItem[] = [
      { label: "Open", icon: <FolderOpen size={15} />, action: () => openEntry(one ?? es[0]) },
      ...(one && !one.isDir ? [{ label: "Quick Look", icon: <Eye size={15} />, kbd: "Space", action: () => quickLook(one) }] : []),
      "sep",
      { label: "Download to Downloads", icon: <Download size={15} />, action: () => download(es) },
      { label: "Download to…", icon: <HardDriveDownload size={15} />, action: () => downloadTo(es) },
      "sep",
      ...(one ? [{ label: "Rename", icon: <Pencil size={15} />, kbd: "↩", action: () => setRenaming(one.path) }] : []),
      { label: "Move to…", icon: <FolderInput size={15} />, kbd: "⌘X", action: () => setClip("cut", es) },
      { label: "Copy", icon: <Copy size={15} />, kbd: "⌘C", action: () => setClip("copy", es) },
      ...(one?.isDir ? [{ label: "Add to Favorites", icon: <Star size={15} />, action: () => addFavorite(one) }] : []),
      { label: "Copy path", icon: <Link size={15} />, action: () => navigator.clipboard?.writeText(es.map((x) => x.path).join("\n")) },
      "sep",
      { label: es.length > 1 ? `Delete ${es.length} items` : "Delete", icon: <Trash2 size={15} />, kbd: "⌘⌫", danger: true, action: () => remove(es) },
    ];
    openMenu(e.clientX, e.clientY, items);
  };

  const onBackgroundContext = (e: MouseEvent) => {
    if ((e.target as HTMLElement).closest(".frow, .tile")) return;
    e.preventDefault();
    sel.clear();
    openMenu(e.clientX, e.clientY, [
      { label: "New folder", icon: <FolderPlus size={15} />, kbd: "⌘⇧N", action: newFolder },
      { label: "Upload files…", icon: <Upload size={15} />, action: upload },
      { label: "Paste", icon: <ClipboardPaste size={15} />, kbd: "⌘V", action: paste },
      ...(b.path() !== "/" ? ["sep" as const, { label: "Add this folder to Favorites", icon: <Star size={15} />, action: () => addFavorite({ name: b.path().split("/").pop()!, path: b.path(), isDir: true } as Entry) }] : []),
    ]);
  };

  // ---- keyboard ----
  const onKey = (e: KeyboardEvent) => {
    if (view() !== "browse" || !dev() || document.querySelector(".scrim, .menu-layer")) return;
    const typing = (e.target as HTMLElement)?.tagName === "INPUT";
    const k = e.key.toLowerCase();
    if (e.metaKey && k === "f") { e.preventDefault(); searchInput?.focus(); searchInput?.select(); return; }
    if (typing || renaming()) return;
    const cur = () => b.entries()[sel.cursor()] ?? picked()[0];
    const step = (d: number) => { sel.move(d, e.shiftKey); listApi?.ensureVisible(sel.cursor()); };
    const cols = () => (b.viewMode() === "grid" ? listApi?.columns?.() ?? 1 : 1);

    if (e.metaKey && e.shiftKey && k === "n") { e.preventDefault(); newFolder(); }
    else if (e.metaKey && k === "arrowup") { e.preventDefault(); b.up(); }
    else if (e.metaKey && k === "arrowdown") { e.preventDefault(); openEntry(cur()); }
    else if (e.metaKey && k === "[") { e.preventDefault(); b.back(); }
    else if (e.metaKey && k === "]") { e.preventDefault(); b.forward(); }
    else if (e.metaKey && k === "backspace") { e.preventDefault(); remove(picked()); }
    else if (e.metaKey && k === "a") { e.preventDefault(); sel.all(); }
    else if (e.metaKey && k === "c") { e.preventDefault(); setClip("copy", picked()); }
    else if (e.metaKey && k === "x") { e.preventDefault(); setClip("cut", picked()); }
    else if (e.metaKey && k === "v") { e.preventDefault(); paste(); }
    else if (e.metaKey && k === "r") { e.preventDefault(); b.refresh(); }
    else if (e.metaKey) return;
    else if (k === "arrowdown") { e.preventDefault(); step(cols()); }
    else if (k === "arrowup") { e.preventDefault(); step(-cols()); }
    else if (k === "arrowright" && cols() > 1) { e.preventDefault(); step(1); }
    else if (k === "arrowleft" && cols() > 1) { e.preventDefault(); step(-1); }
    else if (k === " ") { e.preventDefault(); quickLook(cur()); }
    else if (k === "f2" || (k === "enter" && picked().length === 1 && !picked()[0].isDir)) { e.preventDefault(); if (picked().length === 1) setRenaming(picked()[0].path); }
    else if (k === "enter") { e.preventDefault(); openEntry(cur()); }
    else if (k === "backspace" && !e.metaKey) { e.preventDefault(); b.up(); }
    else if (k === "escape") { sel.clear(); b.setClipboard(null); }
  };
  onMount(() => window.addEventListener("keydown", onKey));
  onCleanup(() => window.removeEventListener("keydown", onKey));

  const handlers = {
    onRowMouseDown, onOpen: (i: number) => openEntry(b.entries()[i]), onContext,
    onRename: rename, onRenameCancel: () => setRenaming(null), onBackground: () => sel.clear(),
  };
  const catLabel = () => CATEGORIES.find((c) => c.id === b.category())?.label;
  const selectedBytes = () => picked().reduce((n, e) => n + (e.isDir ? 0 : e.size), 0);

  return (
    <>
      <TopBar title={<Breadcrumbs root={storage()?.name ?? "Phone"} path={b.path()} onOpen={(p) => b.open(dev()!.id, storageId(), p)} />} />
      <BrowserToolbar
        b={b} selectedCount={picked().length} searchRef={(el) => (searchInput = el)}
        onUpload={upload} onDownload={() => download(picked())} onNewFolder={newFolder}
      />
      <Show when={catLabel()}>
        <div class="filter-chip-row">
          <span class="filter-chip">Showing {catLabel()} in this folder <button onClick={() => setCategoryFilter(null)} aria-label="Clear filter">×</button></span>
        </div>
      </Show>
      <div
        class="bpane" data-file-drop-target data-dev={dev()?.id} data-storage={String(storageId())} data-dir={b.path()}
        onContextMenu={onBackgroundContext}
      >
        <Switch>
          <Match when={b.error()}>
            <EmptyState icon={<FolderOpen size={24} />} title="Couldn't open this folder" body={b.error()!}>
              <button class="btn" onClick={() => b.refresh()}>Try again</button>
            </EmptyState>
          </Match>
          <Match when={!b.loading() && b.entries().length === 0}>
            <EmptyState
              icon={<Upload size={24} />}
              title={b.query() ? `No matches for “${b.query()}”` : b.category() ? `No ${catLabel()?.toLowerCase()} here` : "This folder is empty"}
              body={b.query() || b.category() ? undefined : "Drop files from Finder here, or press ⌘V to paste files you copied."}
            />
          </Match>
          <Match when={b.viewMode() === "grid"}>
            <FileGrid {...handlers} entries={b.entries()} sel={sel} renaming={renaming()} dev={dev()!.id} storage={storageId()} scrollRef={(a) => (listApi = a)} />
          </Match>
          <Match when={true}>
            <FileList {...handlers} entries={b.entries()} sel={sel} renaming={renaming()} sort={b.sort()} onSort={b.toggleSort} scrollRef={(a) => (listApi = a)} />
          </Match>
        </Switch>
        <div class="drop-hint"><Upload size={22} /><span>Drop to copy into <strong>{b.path() === "/" ? storage()?.name : b.path().split("/").pop()}</strong></span></div>
      </div>
      <footer class="bstatus muted">
        <span>{b.loading() ? "Loading…" : plural(b.entries().length, "item")}</span>
        <Show when={picked().length > 0}>
          <span>· {picked().length} selected{selectedBytes() > 0 ? ` · ${formatBytes(selectedBytes())}` : ""}</span>
        </Show>
        <Show when={b.clipboard()?.mode === "cut"}>
          <span class="bstatus-clip"><Scissors size={12} /> {plural(b.clipboard()!.paths.length, "item")} to move</span>
        </Show>
        <span class="spacer" />
        <Show when={storage()}><span>{formatBytes(storage()!.free)} free</span></Show>
      </footer>
    </>
  );
}
