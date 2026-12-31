import { api, errorMessage } from "./api";
import { askConflict, toast, type Choice } from "../stores/ui";
import type { JobSpec } from "../stores/types";

async function enqueue(spec: JobSpec, run: (s: JobSpec) => Promise<string>): Promise<boolean> {
  try {
    const clashes = (await api.transfers.Conflicts(spec)) ?? [];
    let conflict: Choice | "" = "";
    if (clashes.length > 0) {
      const choice = await askConflict(clashes);
      if (!choice) return false;
      conflict = choice;
    }
    await run({ ...spec, conflict: conflict as JobSpec["conflict"] });
    return true;
  } catch (e) {
    toast(errorMessage(e), "error");
    return false;
  }
}

/** Queues Mac files/folders for upload into a phone folder, asking about name clashes first. */
export function sendToPhone(dev: string, storage: number, destDir: string, sources: string[]): Promise<boolean> {
  if (sources.length === 0) return Promise.resolve(false);
  const spec = { deviceId: dev, storageId: storage, direction: "upload", sources, destDir, conflict: "" } as unknown as JobSpec;
  return enqueue(spec, (s) => api.transfers.Upload(s));
}

/** Queues phone paths for download into a Mac folder (the default download folder when destDir is omitted). */
export function saveToMac(dev: string, storage: number, paths: string[], destDir = ""): Promise<boolean> {
  if (paths.length === 0) return Promise.resolve(false);
  const spec = { deviceId: dev, storageId: storage, direction: "download", sources: paths, destDir, conflict: "" } as unknown as JobSpec;
  return enqueue(spec, (s) => api.transfers.Download(s));
}
