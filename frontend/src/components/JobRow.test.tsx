import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@solidjs/testing-library";
import JobRow from "./JobRow";
import type { Snapshot } from "../stores/types";

const job = (over: Record<string, unknown>): Snapshot => ({
  id: "j1", title: "IMG_0001.jpg and 41 more", state: "running", reason: "", bytesTotal: 4.8e9, bytesDone: 1.2e9,
  filesTotal: 42, filesDone: 10, createdAt: "", speedBps: 42.3e6, etaSeconds: 120, current: "IMG_0011.jpg",
  spec: { deviceId: "d", storageId: 1, direction: "download", sources: [], destDir: "/Users/me/Downloads/TriDroid", conflict: "keepBoth" },
  ...over,
}) as Snapshot;

const noop = () => {};
const handlers = { onPause: noop, onResume: noop, onCancel: noop, onRetry: noop, onReveal: noop };

describe("JobRow", () => {
  it("shows bytes, speed and time left for a running job", () => {
    render(() => <JobRow job={job({})} {...handlers} />);
    expect(screen.getByText("1.2 GB of 4.8 GB · 42.3 MB/s · 2 min left")).toBeInTheDocument();
    expect(screen.getByText("IMG_0011.jpg")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Pause" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Resume" })).toBeNull();
  });

  it("shows Paused with Resume and no Pause, and an amber bar", () => {
    const onResume = vi.fn();
    render(() => <JobRow job={job({ state: "paused", speedBps: 0 })} {...handlers} onResume={onResume} />);
    expect(screen.getByText("Paused")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Resume" }));
    expect(onResume).toHaveBeenCalledWith("j1");
    expect(screen.getByRole("progressbar").classList.contains("paused")).toBe(true);
  });

  it("shows the failure reason with Retry and a rose bar", () => {
    render(() => <JobRow job={job({ state: "failed", reason: "Phone disconnected", speedBps: 0 })} {...handlers} />);
    expect(screen.getByText("Phone disconnected")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(screen.getByRole("progressbar").classList.contains("failed")).toBe(true);
  });

  it("offers Show in Finder for completed downloads only", () => {
    render(() => <JobRow job={job({ state: "completed", bytesDone: 4.8e9 })} {...handlers} />);
    expect(screen.getByRole("button", { name: "Show in Finder" })).toBeInTheDocument();
    render(() => <JobRow job={job({ id: "j2", state: "completed", spec: { ...job({}).spec, direction: "upload" } as never })} {...handlers} />);
    expect(screen.getAllByRole("button", { name: "Show in Finder" })).toHaveLength(1);
  });
});
