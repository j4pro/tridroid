import { Archive, File, FileText, Folder, Image, Music, Package, Video } from "lucide-solid";
import type { Entry } from "../stores/types";

const ICONS: Record<string, typeof File> = {
  folder: Folder, image: Image, video: Video, audio: Music, document: FileText, apk: Package, archive: Archive,
};

export function EntryIcon(props: { entry: Entry; size?: number }) {
  const Icon = ICONS[props.entry.isDir ? "folder" : props.entry.category] ?? File;
  return (
    <span class={`entry-icon cat-${props.entry.isDir ? "folder" : props.entry.category}`}>
      <Icon size={props.size ?? 16} />
    </span>
  );
}

const KIND: Record<string, string> = {
  folder: "Folder", image: "Image", video: "Video", audio: "Audio", document: "Document", apk: "Android app", archive: "Archive",
};

export function kindLabel(e: Entry): string {
  if (e.isDir) return "Folder";
  const ext = e.name.includes(".") ? e.name.split(".").pop()!.toUpperCase() : "";
  const k = KIND[e.category];
  return k ? (ext ? `${ext} ${k.toLowerCase()}` : k) : ext ? `${ext} file` : "File";
}

export const thumbURL = (dev: string, storage: number, path: string) =>
  `/thumb?d=${encodeURIComponent(dev)}&s=${storage}&p=${encodeURIComponent(path)}`;
