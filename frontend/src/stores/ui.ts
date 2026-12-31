import { createSignal } from "solid-js";

export type Toast = { id: number; text: string; kind: "info" | "error" };
const [toasts, setToasts] = createSignal<Toast[]>([]);
let nextId = 1;

export { toasts };

export function toast(text: string, kind: Toast["kind"] = "info") {
  const id = nextId++;
  setToasts((t) => [...t, { id, text, kind }]);
  setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), kind === "error" ? 6000 : 3200);
}

export type ConfirmOptions = { title: string; body: string; confirm: string; danger?: boolean };
type Pending = ConfirmOptions & { resolve: (ok: boolean) => void };
const [pending, setPending] = createSignal<Pending | null>(null);
export { pending as pendingConfirm };

export function confirmDialog(opts: ConfirmOptions): Promise<boolean> {
  return new Promise((resolve) => setPending({ ...opts, resolve }));
}

export function resolveConfirm(ok: boolean) {
  const p = pending();
  setPending(null);
  p?.resolve(ok);
}

export type Choice = "keepBoth" | "replace" | "skip";
type ConflictPending = { names: string[]; resolve: (c: Choice | null) => void };
const [conflict, setConflict] = createSignal<ConflictPending | null>(null);
export { conflict as pendingConflict };

export function askConflict(names: string[]): Promise<Choice | null> {
  return new Promise((resolve) => setConflict({ names, resolve }));
}

export function resolveConflict(c: Choice | null) {
  const p = conflict();
  setConflict(null);
  p?.resolve(c);
}

export type MenuItem = { label: string; icon?: any; kbd?: string; danger?: boolean; action: () => void } | "sep";
const [menu, setMenu] = createSignal<{ x: number; y: number; items: MenuItem[] } | null>(null);
export { menu };
export const openMenu = (x: number, y: number, items: MenuItem[]) => setMenu({ x, y, items });
export const closeMenu = () => setMenu(null);
