import { batch, createMemo, createSignal } from "solid-js";
import type { Entry } from "./types";

export type SortKey = "name" | "size" | "modified" | "kind";
export type Sort = { key: SortKey; dir: "asc" | "desc" };
export type Clipboard = { mode: "copy" | "cut"; dev: string; storage: number; paths: string[] } | null;

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

function ext(name: string) {
  const i = name.lastIndexOf(".");
  return i > 0 ? name.slice(i + 1).toLowerCase() : "";
}

/** Folders always first; within each group by the chosen key, ties broken by name. */
export function sortEntries(list: Entry[], sort: Sort): Entry[] {
  const sign = sort.dir === "asc" ? 1 : -1;
  const by = (a: Entry, b: Entry): number => {
    switch (sort.key) {
      case "size": return a.size - b.size;
      case "modified": return Date.parse(a.modified) - Date.parse(b.modified);
      case "kind": return collator.compare(a.category + ext(a.name), b.category + ext(b.name));
      default: return collator.compare(a.name, b.name);
    }
  };
  return [...list].sort((a, b) => {
    if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
    const r = a.isDir && sort.key === "size" ? 0 : by(a, b) * sign;
    return r || collator.compare(a.name, b.name);
  });
}

/** Case-insensitive substring match; a category keeps folders so the user can keep drilling down. */
export function filterEntries(list: Entry[], query: string, category: string | null): Entry[] {
  const q = query.trim().toLowerCase();
  return list.filter((e) => {
    if (q && !e.name.toLowerCase().includes(q)) return false;
    if (category && !e.isDir && e.category !== category) return false;
    return true;
  });
}

export function parentOf(p: string): string {
  if (p === "/" || p === "") return "/";
  const i = p.replace(/\/+$/, "").lastIndexOf("/");
  return i <= 0 ? "/" : p.slice(0, i);
}

export function joinPath(dir: string, name: string): string {
  return dir === "/" ? `/${name}` : `${dir}/${name}`;
}

type Loc = { dev: string; storage: number; path: string };
type Deps = {
  list: (dev: string, storage: number, path: string) => Promise<Entry[] | null>;
  reload?: (dev: string, storage: number, path: string) => Promise<Entry[] | null>;
};

export function createBrowser(deps: Deps) {
  const [loc, setLoc] = createSignal<Loc | null>(null);
  const [raw, setRaw] = createSignal<Entry[]>([]);
  const [loading, setLoading] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [sort, setSort] = createSignal<Sort>({ key: "name", dir: "asc" });
  const [query, setQuery] = createSignal("");
  const [category, setCategory] = createSignal<string | null>(null);
  const [viewMode, setViewMode] = createSignal<"list" | "grid">("list");
  const [clipboard, setClipboard] = createSignal<Clipboard>(null);
  const [past, setPast] = createSignal<Loc[]>([]);
  const [future, setFuture] = createSignal<Loc[]>([]);
  let token = 0;

  const entries = createMemo(() => sortEntries(filterEntries(raw(), query(), category()), sort()));

  async function load(l: Loc, force = false) {
    const my = ++token;
    batch(() => {
      setLoc(l);
      setLoading(true);
      setError(null);
    });
    try {
      const fn = force && deps.reload ? deps.reload : deps.list;
      const list = (await fn(l.dev, l.storage, l.path)) ?? [];
      if (my !== token) return;
      batch(() => {
        setRaw(list);
        setLoading(false);
      });
    } catch (e) {
      if (my !== token) return;
      batch(() => {
        setRaw([]);
        setError(e instanceof Error ? e.message : String(e));
        setLoading(false);
      });
    }
  }

  async function open(dev: string, storage: number, path: string) {
    const cur = loc();
    if (cur && (cur.dev !== dev || cur.storage !== storage || cur.path !== path)) {
      setPast((p) => [...p, cur]);
      setFuture([]);
    }
    if (!cur || cur.path !== path) setQuery("");
    await load({ dev, storage, path });
  }

  return {
    loc, path: () => loc()?.path ?? "/", entries, raw, loading, error,
    sort, setSort, query, setQuery, category, setCategory, viewMode, setViewMode, clipboard, setClipboard,
    canBack: () => past().length > 0,
    canForward: () => future().length > 0,
    canUp: () => (loc()?.path ?? "/") !== "/",
    open,
    async back() {
      const p = past();
      const cur = loc();
      if (!p.length || !cur) return;
      setPast(p.slice(0, -1));
      setFuture((f) => [cur, ...f]);
      await load(p[p.length - 1]);
    },
    async forward() {
      const f = future();
      const cur = loc();
      if (!f.length || !cur) return;
      setFuture(f.slice(1));
      setPast((p) => [...p, cur]);
      await load(f[0]);
    },
    async up() {
      const cur = loc();
      if (!cur || cur.path === "/") return;
      await open(cur.dev, cur.storage, parentOf(cur.path));
    },
    refresh: (force = true) => (loc() ? load(loc()!, force) : Promise.resolve()),
    /** Re-list quietly when the backend reports a change in this folder. */
    changed(dev: string, storage: number, dir: string) {
      const cur = loc();
      if (cur && cur.dev === dev && cur.storage === storage && cur.path === dir) return load(cur);
    },
    toggleSort(key: SortKey) {
      const s = sort();
      setSort(s.key === key ? { key, dir: s.dir === "asc" ? "desc" : "asc" } : { key, dir: key === "name" || key === "kind" ? "asc" : "desc" });
    },
  };
}

export type Browser = ReturnType<typeof createBrowser>;

/** Finder-style "name", "name 2", "name 3"… avoiding existing names case-insensitively. */
export function uniqueName(existing: string[], base: string): string {
  const taken = new Set(existing.map((n) => n.toLowerCase()));
  if (!taken.has(base.toLowerCase())) return base;
  for (let i = 2; ; i++) if (!taken.has(`${base} ${i}`.toLowerCase())) return `${base} ${i}`;
}

export const COPY_UNSUPPORTED = "Copying within the phone isn't supported over MTP — use Cut to move";
export const MOVE_ACROSS_UNSUPPORTED = "Moving between storages isn't supported over MTP — download and upload instead";

export type PasteAction =
  | { kind: "move"; paths: string[] }
  | { kind: "upload"; files: string[] }
  | { kind: "unsupported"; message: string }
  | { kind: "none" };

/** What ⌘V means here: a pending in-app cut wins, then Finder files on the pasteboard, then an in-app copy. */
export function decidePaste(clip: Clipboard, pasteboard: string[], here: { dev: string; storage: number; path: string }): PasteAction {
  if (clip?.mode === "cut") {
    if (clip.dev !== here.dev || clip.storage !== here.storage) return { kind: "unsupported", message: MOVE_ACROSS_UNSUPPORTED };
    return { kind: "move", paths: clip.paths };
  }
  if (pasteboard.length > 0) return { kind: "upload", files: pasteboard };
  if (clip?.mode === "copy") return { kind: "unsupported", message: COPY_UNSUPPORTED };
  return { kind: "none" };
}
