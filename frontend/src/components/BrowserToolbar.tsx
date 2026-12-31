import { ArrowLeft, ArrowRight, ArrowUp, Download, FolderPlus, LayoutGrid, List, RefreshCw, Search, Upload, X } from "lucide-solid";
import type { Browser } from "../stores/browser";

export default function BrowserToolbar(props: {
  b: Browser; selectedCount: number; searchRef: (el: HTMLInputElement) => void;
  onUpload: () => void; onDownload: () => void; onNewFolder: () => void;
}) {
  const b = props.b;
  return (
    <div class="btoolbar">
      <div class="btn-group">
        <button class="icon-btn" title="Back (⌘[)" disabled={!b.canBack()} onClick={() => b.back()}><ArrowLeft size={16} /></button>
        <button class="icon-btn" title="Forward (⌘])" disabled={!b.canForward()} onClick={() => b.forward()}><ArrowRight size={16} /></button>
        <button class="icon-btn" title="Enclosing folder (⌘↑)" disabled={!b.canUp()} onClick={() => b.up()}><ArrowUp size={16} /></button>
        <button class="icon-btn" title="Refresh (⌘R)" onClick={() => b.refresh()}><RefreshCw size={15} classList={{ spin: b.loading() }} /></button>
      </div>
      <label class="field search">
        <Search size={14} class="faint" />
        <input ref={props.searchRef} placeholder="Search this folder" value={b.query()} onInput={(e) => b.setQuery(e.currentTarget.value)}
          onKeyDown={(e) => { if (e.key === "Escape") { b.setQuery(""); e.currentTarget.blur(); } }} />
        {b.query() && <button class="icon-btn tiny" title="Clear" onClick={() => b.setQuery("")}><X size={12} /></button>}
      </label>
      <div class="spacer" />
      <div class="seg" role="group" aria-label="View">
        <button classList={{ on: b.viewMode() === "list" }} title="List" onClick={() => b.setViewMode("list")}><List size={15} /></button>
        <button classList={{ on: b.viewMode() === "grid" }} title="Grid" onClick={() => b.setViewMode("grid")}><LayoutGrid size={15} /></button>
      </div>
      <button class="icon-btn" title="New folder (⌘⇧N)" onClick={props.onNewFolder}><FolderPlus size={16} /></button>
      <button class="btn" onClick={props.onUpload}><Upload size={15} /> Upload</button>
      <button class="btn primary" disabled={props.selectedCount === 0} onClick={props.onDownload}>
        <Download size={15} /> Download{props.selectedCount > 1 ? ` ${props.selectedCount}` : ""}
      </button>
    </div>
  );
}
