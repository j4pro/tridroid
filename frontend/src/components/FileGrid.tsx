import { For, Show, createSignal, onMount } from "solid-js";
import type { Entry } from "../stores/types";
import type { Selection } from "../stores/selection";
import { EntryIcon, thumbURL } from "../lib/icons";
import { formatBytes } from "../lib/format";
import RenameField from "./RenameField";
import type { RowHandlers } from "./FileList";

export const TILE_WIDTH = 140;

function Thumb(props: { dev: string; storage: number; entry: Entry }) {
  const [failed, setFailed] = createSignal(false);
  const wants = () => !props.entry.isDir && (props.entry.category === "image" || props.entry.category === "video");
  return (
    <div class="tile-art">
      <Show when={wants() && !failed()} fallback={<EntryIcon entry={props.entry} size={30} />}>
        <img src={thumbURL(props.dev, props.storage, props.entry.path)} loading="lazy" decoding="async" alt="" draggable={false} onError={() => setFailed(true)} />
      </Show>
    </div>
  );
}

export default function FileGrid(props: RowHandlers & {
  entries: Entry[]; sel: Selection; renaming: string | null; dev: string; storage: number;
  scrollRef: (api: { ensureVisible: (i: number) => void; columns: () => number }) => void;
}) {
  let box!: HTMLDivElement;
  onMount(() =>
    props.scrollRef({
      ensureVisible: (i) => (box.querySelector(`[data-index="${i}"]`) as HTMLElement | null)?.scrollIntoView?.({ block: "nearest" }),
      columns: () => Math.max(1, Math.floor((box.clientWidth - 16) / (TILE_WIDTH + 10))),
    }),
  );
  return (
    <div class="fgrid" ref={box} onMouseDown={(e) => { if (e.target === box) props.onBackground(); }}>
      <For each={props.entries}>
        {(e, i) => (
          <div
            class="tile" data-index={i()}
            classList={{ sel: props.sel.isSelected(i()), cursor: props.sel.cursor() === i() }}
            onMouseDown={(ev) => props.onRowMouseDown(i(), ev)}
            onDblClick={() => props.onOpen(i())}
            onContextMenu={(ev) => { ev.preventDefault(); props.onContext(i(), ev); }}
            title={e.name}
          >
            <Thumb dev={props.dev} storage={props.storage} entry={e} />
            <Show when={props.renaming === e.path} fallback={<span class="tile-name">{e.name}</span>}>
              <RenameField name={e.name} isDir={e.isDir} onCommit={(n) => props.onRename(e, n)} onCancel={props.onRenameCancel} />
            </Show>
            <span class="tile-meta faint">{e.isDir ? "Folder" : formatBytes(e.size)}</span>
          </div>
        )}
      </For>
    </div>
  );
}
