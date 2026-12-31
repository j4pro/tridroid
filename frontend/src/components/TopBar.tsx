import type { JSX } from "solid-js";

/** Draggable window header with a title and right-aligned actions. */
export default function TopBar(props: { title: JSX.Element; children?: JSX.Element; left?: JSX.Element }) {
  return (
    <header class="topbar drag">
      <h1>{props.title}</h1>
      {props.left}
      <div class="spacer" />
      <div class="topbar-actions no-drag">{props.children}</div>
    </header>
  );
}
