import { Archive, File, FileText, Image, Music, Package, Video } from "lucide-solid";

/** Display order and labels for phonefs categories. */
export const CATEGORIES = [
  { id: "image", label: "Photos", icon: Image },
  { id: "video", label: "Videos", icon: Video },
  { id: "audio", label: "Music & audio", icon: Music },
  { id: "document", label: "Documents", icon: FileText },
  { id: "apk", label: "Apps", icon: Package },
  { id: "archive", label: "Archives", icon: Archive },
  { id: "other", label: "Other", icon: File },
] as const;

export type CategoryId = (typeof CATEGORIES)[number]["id"];
