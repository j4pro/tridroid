import type { JSX } from "solid-js";

export default function EmptyState(props: { icon: JSX.Element; title: string; body?: string; children?: JSX.Element }) {
  return (
    <div class="empty">
      <div class="glyph">{props.icon}</div>
      <h3>{props.title}</h3>
      {props.body && <p class="muted">{props.body}</p>}
      {props.children}
    </div>
  );
}
