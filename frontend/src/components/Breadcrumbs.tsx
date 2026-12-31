import { For } from "solid-js";
import { ChevronRight } from "lucide-solid";

/** Clickable path segments; the root is labelled with the storage name. */
export default function Breadcrumbs(props: { root: string; path: string; onOpen: (path: string) => void }) {
  const parts = () => props.path.split("/").filter(Boolean);
  return (
    <nav class="crumbs no-drag" aria-label="Folder path">
      <button class="crumb" onClick={() => props.onOpen("/")}>{props.root}</button>
      <For each={parts()}>
        {(p, i) => (
          <>
            <ChevronRight size={13} class="crumb-sep" />
            <button class="crumb" classList={{ current: i() === parts().length - 1 }} onClick={() => props.onOpen("/" + parts().slice(0, i() + 1).join("/"))}>
              {p}
            </button>
          </>
        )}
      </For>
    </nav>
  );
}
