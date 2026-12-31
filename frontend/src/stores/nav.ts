import { createSignal } from "solid-js";

export type View = "home" | "browse" | "category" | "transfers" | "settings";
export type Location = { storage: number; path: string };

const [view, setView] = createSignal<View>("home");
const [location, setLocationSignal] = createSignal<Location | null>(null);
const [categoryFilter, setCategoryFilter] = createSignal<string | null>(null);

export { view, setView, location, categoryFilter, setCategoryFilter };

/** Opens the browser at a folder. */
export function browse(storage: number, path: string, category: string | null = null) {
  setLocationSignal({ storage, path });
  setCategoryFilter(category);
  setView("browse");
}

export const setLocation = (l: Location) => setLocationSignal(l);

export type CategoryPage = { storage: number; category: string };
const [categoryPage, setCategoryPage] = createSignal<CategoryPage | null>(null);
export { categoryPage };

/** Shows every file of one kind (photos, videos…) from anywhere on a storage. */
export function openCategory(storage: number, category: string) {
  setCategoryPage({ storage, category });
  setView("category");
}

const [transfersTab, setTransfersTab] = createSignal<"active" | "history">("active");
export { transfersTab, setTransfersTab };
