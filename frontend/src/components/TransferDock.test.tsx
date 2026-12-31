import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent } from "@solidjs/testing-library";

const { Pause, Resume } = vi.hoisted(() => ({ Pause: vi.fn(() => Promise.resolve()), Resume: vi.fn(() => Promise.resolve()) }));
vi.mock("../lib/api", () => ({
  api: { transfers: { Pause, Resume, Cancel: vi.fn(() => Promise.resolve()), PauseAll: vi.fn(() => Promise.resolve()), ResumeAll: vi.fn(() => Promise.resolve()) } },
  errorMessage: (e: unknown) => String(e),
}));

import TransferDock from "./TransferDock";
import { transfers } from "../stores/transfers";
import { setView } from "../stores/nav";
import type { Snapshot } from "../stores/types";

const job = (id: string, over: Record<string, unknown> = {}) => ({
  id, title: `Upload ${id}`, state: "running", reason: "", bytesTotal: 4e8, bytesDone: 1e8, filesTotal: 1, filesDone: 0,
  createdAt: "", speedBps: 38e6, etaSeconds: 8, current: "", spec: { direction: "upload", destDir: "/DCIM", sources: [] },
  ...over,
}) as unknown as Snapshot;

beforeEach(() => { vi.useFakeTimers(); setView("browse"); transfers.apply([]); });
afterEach(() => vi.useRealTimers());

describe("TransferDock", () => {
  it("stays hidden until a transfer starts, then pops up with progress", () => {
    render(() => <TransferDock />);
    expect(screen.queryByRole("region", { name: "Transfers" })).toBeNull();
    transfers.apply([job("a")]);
    const dock = screen.getByRole("region", { name: "Transfers" });
    expect(dock.textContent).toContain("Upload a");
    expect(dock.textContent).toContain("25%");
    expect(dock.textContent).toContain("38.0 MB/s");
  });

  it("pauses and resumes a transfer from the dock", () => {
    render(() => <TransferDock />);
    transfers.apply([job("a")]);
    fireEvent.click(screen.getByRole("button", { name: "Pause Upload a" }));
    expect(Pause).toHaveBeenCalledWith("a");
    transfers.apply([job("a", { state: "paused", speedBps: 0 })]);
    fireEvent.click(screen.getByRole("button", { name: "Resume Upload a" }));
    expect(Resume).toHaveBeenCalledWith("a");
  });

  it("collapses to a summary bar and expands again", () => {
    render(() => <TransferDock />);
    transfers.apply([job("a"), job("b")]);
    fireEvent.click(screen.getByRole("button", { name: "Collapse" }));
    expect(screen.queryByText("Upload b")).toBeNull();
    expect(screen.getByRole("region", { name: "Transfers" }).textContent).toContain("2 transfers");
    fireEvent.click(screen.getByRole("button", { name: "Expand" }));
    expect(screen.getByText("Upload b")).toBeInTheDocument();
  });

  it("says All done when everything finishes, then hides itself", () => {
    render(() => <TransferDock />);
    transfers.apply([job("a")]);
    transfers.apply([]);
    expect(screen.getByRole("region", { name: "Transfers" }).textContent).toContain("All done");
    vi.advanceTimersByTime(5000);
    expect(screen.queryByRole("region", { name: "Transfers" })).toBeNull();
  });

  it("stays closed after the user closes it, until a new transfer starts", () => {
    render(() => <TransferDock />);
    transfers.apply([job("a")]);
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("region", { name: "Transfers" })).toBeNull();
    transfers.apply([job("a", { bytesDone: 2e8 })]);
    expect(screen.queryByRole("region", { name: "Transfers" })).toBeNull();
    transfers.apply([job("a", { bytesDone: 2e8 }), job("b")]);
    expect(screen.getByRole("region", { name: "Transfers" })).toBeInTheDocument();
  });

  it("isn't shown on the Transfers screen, which already lists everything", () => {
    setView("transfers");
    render(() => <TransferDock />);
    transfers.apply([job("a")]);
    expect(screen.queryByRole("region", { name: "Transfers" })).toBeNull();
  });
});
