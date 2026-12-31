import type { Component } from "solid-js";
import { formatBytes } from "../lib/format";

export default function CategoryCard(props: {
  id: string; label: string; icon: Component<{ size?: number }>; count: number; bytes: number; loading: boolean; onOpen: () => void;
}) {
  return (
    <button class={`catcard cat-${props.id}`} data-testid="category-card" onClick={props.onOpen}>
      <span class="catcard-icon"><props.icon size={20} /></span>
      <span class="catcard-label">{props.label}</span>
      <span class="catcard-stats">
        <strong>{props.loading && props.count === 0 ? "…" : props.count.toLocaleString("en-US")}</strong>
        <span class="muted">{props.loading && props.bytes === 0 ? "Counting" : formatBytes(props.bytes)}</span>
      </span>
    </button>
  );
}
