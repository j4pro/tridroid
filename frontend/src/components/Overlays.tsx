import { For, Show, onCleanup, onMount } from "solid-js";
import { CircleAlert, Info } from "lucide-solid";
import {
  toasts, pendingConfirm, resolveConfirm, pendingConflict, resolveConflict, menu, closeMenu,
} from "../stores/ui";
import { plural } from "../lib/format";

/** Confirm dialog, conflict dialog, context menu and toasts: everything that floats. */
export default function Overlays() {
  const onKey = (e: KeyboardEvent) => {
    if (e.key !== "Escape") return;
    if (menu()) closeMenu();
    else if (pendingConfirm()) resolveConfirm(false);
    else if (pendingConflict()) resolveConflict(null);
  };
  onMount(() => window.addEventListener("keydown", onKey));
  onCleanup(() => window.removeEventListener("keydown", onKey));

  return (
    <>
      <Show when={pendingConfirm()}>
        {(c) => (
          <div class="scrim" onClick={() => resolveConfirm(false)}>
            <div class="dialog" role="dialog" aria-modal="true" onClick={(e) => e.stopPropagation()}>
              <h2>{c().title}</h2>
              <p class="muted">{c().body}</p>
              <div class="actions">
                <button class="btn ghost" onClick={() => resolveConfirm(false)}>Cancel</button>
                <button class={c().danger ? "btn danger" : "btn primary"} autofocus onClick={() => resolveConfirm(true)}>
                  {c().confirm}
                </button>
              </div>
            </div>
          </div>
        )}
      </Show>

      <Show when={pendingConflict()}>
        {(c) => (
          <div class="scrim" onClick={() => resolveConflict(null)}>
            <div class="dialog" role="dialog" aria-modal="true" onClick={(e) => e.stopPropagation()}>
              <h2>{c().names.length === 1 ? `“${c().names[0]}” already exists` : `${plural(c().names.length, "item")} already exist`}</h2>
              <Show when={c().names.length > 1}>
                <ul class="conflict-list">
                  <For each={c().names.slice(0, 6)}>{(n) => <li class="ellipsis">{n}</li>}</For>
                  <Show when={c().names.length > 6}><li class="muted">and {c().names.length - 6} more</li></Show>
                </ul>
              </Show>
              <p class="muted">Choose what to do with the items that clash.</p>
              <div class="actions">
                <button class="btn ghost" onClick={() => resolveConflict("skip")}>Skip</button>
                <button class="btn" onClick={() => resolveConflict("replace")}>Replace</button>
                <button class="btn primary" autofocus onClick={() => resolveConflict("keepBoth")}>Keep both</button>
              </div>
            </div>
          </div>
        )}
      </Show>

      <Show when={menu()}>
        {(m) => (
          <div class="menu-layer" onClick={closeMenu} onContextMenu={(e) => { e.preventDefault(); closeMenu(); }}>
            <div
              class="menu" role="menu"
              style={{ left: `${Math.min(m().x, window.innerWidth - 230)}px`, top: `${Math.min(m().y, window.innerHeight - m().items.length * 32 - 16)}px` }}
              onClick={(e) => e.stopPropagation()}
            >
              <For each={m().items}>
                {(it) =>
                  it === "sep" ? <hr /> : (
                    <button role="menuitem" classList={{ danger: !!it.danger }} onClick={() => { closeMenu(); it.action(); }}>
                      <span class="menu-icon">{it.icon}</span>
                      <span class="menu-label">{it.label}</span>
                      {it.kbd && <span class="kbd">{it.kbd}</span>}
                    </button>
                  )}
              </For>
            </div>
          </div>
        )}
      </Show>

      <div class="toasts" aria-live="polite">
        <For each={toasts()}>
          {(t) => (
            <div class="toast" classList={{ error: t.kind === "error" }}>
              {t.kind === "error" ? <CircleAlert size={16} /> : <Info size={16} />}
              <span>{t.text}</span>
            </div>
          )}
        </For>
      </div>
    </>
  );
}
