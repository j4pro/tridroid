import { createMemo, createSignal } from "solid-js";

/** Finder-style multi-selection over indices 0..count-1 of the visible list. */
export function createSelection(count: () => number) {
  const [set, setSet] = createSignal<ReadonlySet<number>>(new Set());
  const [anchor, setAnchor] = createSignal(-1);
  const [cursor, setCursor] = createSignal(-1);

  const selected = createMemo(() => [...set()].filter((i) => i < count()).sort((a, b) => a - b));
  const span = (a: number, b: number) => {
    const out = new Set<number>();
    for (let i = Math.min(a, b); i <= Math.max(a, b); i++) out.add(i);
    return out;
  };

  return {
    selected,
    cursor,
    isSelected: (i: number) => set().has(i),
    click(i: number) {
      setSet(new Set([i]));
      setAnchor(i);
      setCursor(i);
    },
    toggle(i: number) {
      const next = new Set(set());
      if (next.has(i)) next.delete(i);
      else next.add(i);
      setSet(next);
      setAnchor(i);
      setCursor(i);
    },
    range(i: number) {
      const a = anchor() < 0 ? i : anchor();
      setSet(span(a, i));
      setCursor(i);
    },
    /** Arrow-key movement; with extend the range grows from the anchor. */
    move(delta: number, extend: boolean) {
      const n = count();
      if (n === 0) return;
      const from = cursor() < 0 ? (delta > 0 ? -1 : n) : cursor();
      const to = Math.max(0, Math.min(n - 1, from + delta));
      if (extend && anchor() >= 0) {
        setSet(span(anchor(), to));
        setCursor(to);
      } else {
        setSet(new Set([to]));
        setAnchor(to);
        setCursor(to);
      }
    },
    all() {
      setSet(span(0, count() - 1));
    },
    clear() {
      setSet(new Set<number>());
      setAnchor(-1);
      setCursor(-1);
    },
    /** Selects exactly these indices (used after a list reload to keep the selection by name). */
    set(indices: number[]) {
      setSet(new Set(indices));
      if (indices.length) {
        setAnchor(indices[0]);
        setCursor(indices[indices.length - 1]);
      }
    },
  };
}

export type Selection = ReturnType<typeof createSelection>;
