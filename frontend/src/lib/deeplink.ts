import { browse, openCategory, setTransfersTab, setView, type View } from "../stores/nav";

const VIEWS: View[] = ["home", "browse", "category", "transfers", "settings"];

/**
 * Opens the screen named by start parameters (set from the TRIDROID_START environment variable,
 * e.g. "?view=category&cat=image"). Used for demos, screenshots and debugging.
 */
export function applyStartParams(search: string) {
  const q = new URLSearchParams(search);
  const v = q.get("view") as View | null;
  if (!v || !VIEWS.includes(v)) return;
  const storage = Number(q.get("storage") ?? 0);
  if (v === "category") return openCategory(storage, q.get("cat") ?? "image");
  if (v === "browse") return browse(storage, q.get("path") ?? "/");
  if (v === "transfers" && q.get("tab") === "history") setTransfersTab("history");
  setView(v);
}
