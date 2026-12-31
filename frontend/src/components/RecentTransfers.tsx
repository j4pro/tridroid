import { For, Show } from "solid-js";
import { ArrowDownToLine, ArrowUpFromLine, CircleAlert } from "lucide-solid";
import type { Snapshot } from "../stores/types";
import { formatBytes, formatDate } from "../lib/format";

export default function RecentTransfers(props: { items: Snapshot[]; onOpen: () => void }) {
  return (
    <Show when={props.items.length > 0} fallback={<p class="muted small recent-empty">Transfers you finish show up here.</p>}>
      <ul class="recent">
        <For each={props.items}>
          {(j) => (
            <li data-testid="recent-row" onClick={props.onOpen}>
              <span class="recent-icon" classList={{ up: j.spec?.direction === "upload", bad: j.state === "failed" || j.state === "canceled" }}>
                {j.state === "failed" ? <CircleAlert size={15} /> : j.spec?.direction === "upload" ? <ArrowUpFromLine size={15} /> : <ArrowDownToLine size={15} />}
              </span>
              <span class="ellipsis recent-title">{j.title}</span>
              <span class="muted small">{j.state === "completed" ? formatBytes(j.bytesTotal) : j.state === "failed" ? "Failed" : "Canceled"}</span>
              <span class="faint small recent-when">{j.finishedAt ? formatDate(j.finishedAt) : ""}</span>
            </li>
          )}
        </For>
      </ul>
    </Show>
  );
}
