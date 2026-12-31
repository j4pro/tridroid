import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@solidjs/testing-library";

const { Reveal } = vi.hoisted(() => ({ Reveal: vi.fn(() => Promise.resolve()) }));
vi.mock("../lib/api", () => ({ api: { system: { Reveal, OpenFolder: vi.fn() } }, errorMessage: String }));

import HistoryList from "./HistoryList";
import { view, location } from "../stores/nav";
import type { Snapshot } from "../stores/types";

const finished = new Date(2026, 11, 31, 21, 30).toISOString();
const upload = {
  id: "u1", title: "a.mp3 and 2 more", state: "completed", bytesTotal: 15, bytesDone: 15, filesTotal: 3, filesDone: 3, finishedAt: finished,
  spec: { direction: "upload", deviceId: "d", storageId: 65537, destDir: "/Music", sources: [] },
  files: [
    { name: "a.mp3", path: "/Music/a.mp3", size: 5, state: "completed", skipped: false },
    { name: "b.mp3", path: "/Music/b.mp3", size: 5, state: "completed", skipped: false },
    { name: "c.mp3", path: "/Music/c.mp3", size: 5, state: "completed", skipped: true },
  ],
} as unknown as Snapshot;
const download = {
  id: "d1", title: "IMG_1.jpg", state: "completed", bytesTotal: 2e6, bytesDone: 2e6, filesTotal: 1, filesDone: 1, finishedAt: finished,
  spec: { direction: "download", deviceId: "d", storageId: 65537, destDir: "/Users/me/Downloads/TriDroid", sources: ["/DCIM/IMG_1.jpg"] },
  files: [{ name: "IMG_1.jpg", path: "/Users/me/Downloads/TriDroid/IMG_1.jpg", size: 2e6, state: "completed", skipped: false }],
} as unknown as Snapshot;
const old = { ...download, id: "o1", title: "old.zip", files: undefined } as unknown as Snapshot;

describe("HistoryList", () => {
  it("lists every file of every finished transfer", () => {
    render(() => <HistoryList items={[upload, download, old]} />);
    expect(screen.getAllByTestId("history-file").map((r) => r.querySelector(".hf-name")!.textContent))
      .toEqual(["a.mp3", "b.mp3", "c.mp3", "IMG_1.jpg"]);
    expect(screen.getByText("Already there — skipped")).toBeInTheDocument();
    expect(screen.getByText("old.zip")).toBeInTheDocument(); // older entries without a file list still show
    expect(screen.getAllByText("/Music")).toHaveLength(3); // each file shows the folder it went to
    expect(screen.getByText("/Users/me/Downloads/TriDroid")).toBeInTheDocument();
  });

  it("reveals a downloaded file in Finder and opens an uploaded file's folder on the phone", () => {
    render(() => <HistoryList items={[upload, download]} />);
    fireEvent.click(screen.getByRole("button", { name: "Show IMG_1.jpg in Finder" }));
    expect(Reveal).toHaveBeenCalledWith("/Users/me/Downloads/TriDroid/IMG_1.jpg");
    fireEvent.click(screen.getByRole("button", { name: "Show b.mp3 on the phone" }));
    expect(view()).toBe("browse");
    expect(location()).toEqual({ storage: 65537, path: "/Music" });
  });

  it("shows big batches in part with a control to show the rest", () => {
    const many = { ...upload, id: "m", files: Array.from({ length: 30 }, (_, i) => ({ name: `f${i}.jpg`, path: `/x/f${i}.jpg`, size: 1, state: "completed", skipped: false })) } as unknown as Snapshot;
    render(() => <HistoryList items={[many]} />);
    expect(screen.getAllByTestId("history-file")).toHaveLength(20);
    fireEvent.click(screen.getByRole("button", { name: "Show all 30 files" }));
    expect(screen.getAllByTestId("history-file")).toHaveLength(30);
  });
});
