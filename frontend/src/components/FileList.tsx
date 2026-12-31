import { For, Show, createMemo, createSignal, onCleanup, onMount } from "solid-js";
import { ChevronDown, ChevronUp } from "lucide-solid";
import type { Entry } from "../stores/types";
import type { Selection } from "../stores/selection";
import type { Sort, SortKey } from "../stores/browser";
import { EntryIcon, kindLabel } from "../lib/icons";
import { formatBytes, formatDate } from "../lib/format";
import RenameField from "./RenameField";

export const ROW_HEIGHT = 34;
export const VIRTUALIZE_ABOVE = 500;

export type RowHandlers = {
  onRowMouseDown: (i: number, e: MouseEvent) => void;
  onOpen: (i: number) => void;
  onContext: (i: number, e: MouseEvent) => void;
  onRename: (e: Entry, name: string) => void;
  onRenameCancel: () => void;
  onBackground: () => void;
};

export default function FileList(props: RowHandlers & {
  entries: Entry[]; sel: Selection; renaming: string | null; sort: Sort; onSort: (k: SortKey) => void;
  scrollRef: (api: { ensureVisible: (i: number) => void }) => void;
}) {
  let box!: HTMLDivElement;
  const [top, setTop] = createSignal(0);
  const [height, setHeight] = createSignal(800);
  const virtual = () => props.entries.length > VIRTUALIZE_ABOVE;

  onMount(() => {
    setHeight(box.clientHeight || 800);
    if (typeof ResizeObserver !== "undefined") {
      const ro = new ResizeObserver(() => setHeight(box.clientHeight));
      ro.observe(box);
      onCleanup(() => ro.disconnect());
    }
    props.scrollRef({
      ensureVisible(i) {
        const y = i * ROW_HEIGHT;
        if (y < box.scrollTop) box.scrollTop = y;
        else if (y + ROW_HEIGHT > box.scrollTop + box.clientHeight) box.scrollTop = y + ROW_HEIGHT - box.clientHeight;
      },
    });
  });

  const range = createMemo(() => {
    if (!virtual()) return { start: 0, end: props.entries.length };
    const start = Math.max(0, Math.floor(top() / ROW_HEIGHT) - 12);
    return { start, end: Math.min(props.entries.length, start + Math.ceil(height() / ROW_HEIGHT) + 24) };
  });
  const rows = createMemo(() => props.entries.slice(range().start, range().end).map((e, k) => ({ e, i: range().start + k })));

  const Head = (p: { k: SortKey; label: string; class?: string }) => (
    <button class={`th ${p.class ?? ""}`} classList={{ on: props.sort.key === p.k }} onClick={() => props.onSort(p.k)}>
      {p.label}
      <Show when={props.sort.key === p.k}>{props.sort.dir === "asc" ? <ChevronUp size={12} /> : <ChevronDown size={12} />}</Show>
    </button>
  );

  return (
    <div class="flist">
      <div class="flist-head">
        <Head k="name" label="Name" class="c-name" />
        <Head k="size" label="Size" class="c-size" />
        <Head k="kind" label="Kind" class="c-kind" />
        <Head k="modified" label="Modified" class="c-date" />
      </div>
      <div class="flist-body" ref={box} onScroll={() => setTop(box.scrollTop)}
        onMouseDown={(e) => { if (e.target === box || (e.target as HTMLElement).classList.contains("flist-pad")) props.onBackground(); }}>
        <div class="flist-pad" style={{ height: `${virtual() ? props.entries.length * ROW_HEIGHT : 0}px`, position: virtual() ? "relative" : "static" }}>
          <For each={rows()}>
            {(r) => (
              <div
                class="frow" data-index={r.i} role="row"
                classList={{ sel: props.sel.isSelected(r.i), cursor: props.sel.cursor() === r.i }}
                style={virtual() ? { position: "absolute", top: `${r.i * ROW_HEIGHT}px`, left: 0, right: 0 } : undefined}
                onMouseDown={(e) => props.onRowMouseDown(r.i, e)}
                onDblClick={() => props.onOpen(r.i)}
                onContextMenu={(e) => { e.preventDefault(); props.onContext(r.i, e); }}
              >
                <span class="c-name">
                  <EntryIcon entry={r.e} />
                  <Show when={props.renaming === r.e.path} fallback={<span class="ellipsis">{r.e.name}</span>}>
                    <RenameField name={r.e.name} isDir={r.e.isDir} onCommit={(n) => props.onRename(r.e, n)} onCancel={props.onRenameCancel} />
                  </Show>
                </span>
                <span class="c-size muted">{r.e.isDir ? "—" : formatBytes(r.e.size)}</span>
                <span class="c-kind muted ellipsis">{kindLabel(r.e)}</span>
                <span class="c-date muted">{formatDate(r.e.modified)}</span>
              </div>
            )}
          </For>
        </div>
      </div>
    </div>
  );
}
