import { onMount } from "solid-js";

/** Inline name editor; selects the name without its extension like Finder. */
export default function RenameField(props: { name: string; isDir: boolean; onCommit: (name: string) => void; onCancel: () => void }) {
  let input!: HTMLInputElement;
  let done = false;
  onMount(() => {
    input.focus();
    const dot = props.isDir ? -1 : props.name.lastIndexOf(".");
    input.setSelectionRange(0, dot > 0 ? dot : props.name.length);
  });
  const finish = (commit: boolean) => {
    if (done) return;
    done = true;
    const v = input.value.trim();
    if (commit && v && v !== props.name) props.onCommit(v);
    else props.onCancel();
  };
  return (
    <input
      ref={input}
      class="rename"
      value={props.name}
      spellcheck={false}
      onClick={(e) => e.stopPropagation()}
      onDblClick={(e) => e.stopPropagation()}
      onMouseDown={(e) => e.stopPropagation()}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === "Enter") finish(true);
        if (e.key === "Escape") finish(false);
      }}
      onBlur={() => finish(true)}
    />
  );
}
