import { For, type JSX } from "solid-js";
import { Browser as WailsBrowser } from "@wailsio/runtime";
import { FolderOpen } from "lucide-solid";
import TopBar from "../components/TopBar";
import { settings, applySettings } from "../stores/settings";
import { api, errorMessage } from "../lib/api";
import { toast } from "../stores/ui";
import { APP_VERSION, AUTHOR, REPO_URL } from "../lib/version";
import type { Settings as S } from "../stores/types";

const CHUNKS = [4, 8, 16, 32, 64, 128];

async function save(patch: Partial<S>) {
  const next = { ...settings(), ...patch } as S;
  applySettings(next);
  try {
    await api.settings.Set(next);
    applySettings(await api.settings.Get());
  } catch (e) {
    toast(errorMessage(e), "error");
  }
}

function Row(props: { title: string; hint?: string; children: JSX.Element }) {
  return (
    <div class="srow">
      <div class="srow-text"><strong>{props.title}</strong>{props.hint && <span class="muted small">{props.hint}</span>}</div>
      <div class="srow-ctl">{props.children}</div>
    </div>
  );
}

function Toggle(props: { on: boolean; label: string; onChange: (v: boolean) => void }) {
  return (
    <button class="toggle" role="switch" aria-checked={props.on} aria-label={props.label} classList={{ on: props.on }} onClick={() => props.onChange(!props.on)}>
      <span />
    </button>
  );
}

export default function Settings() {
  const s = settings;
  const chooseFolder = async () => {
    const dir = await api.system.ChooseFolder("Choose download folder").catch(() => "");
    if (dir) save({ downloadDir: dir });
  };
  return (
    <>
      <TopBar title="Settings" />
      <div class="content settings">
        <section class="card scard">
          <h3>General</h3>
          <Row title="Appearance">
            <div class="seg wide">
              <For each={[["system", "System"], ["light", "Light"], ["dark", "Dark"]] as const}>
                {([v, label]) => <button classList={{ on: s().theme === v }} onClick={() => save({ theme: v })}>{label}</button>}
              </For>
            </div>
          </Row>
          <Row title="Download folder" hint={s().downloadDir || "~/Downloads/TriDroid"}>
            <button class="btn" onClick={chooseFolder}><FolderOpen size={14} /> Choose…</button>
          </Row>
          <Row title="When a file already exists" hint="Used when you don't pick in the dialog">
            <select class="select" value={s().conflict} onChange={(e) => save({ conflict: e.currentTarget.value })}>
              <option value="keepBoth">Keep both</option>
              <option value="replace">Replace</option>
              <option value="skip">Skip</option>
            </select>
          </Row>
          <Row title="Show hidden files" hint="Files and folders whose names start with a dot">
            <Toggle label="Show hidden files" on={s().showHidden} onChange={(v) => save({ showHidden: v })} />
          </Row>
          <Row title="Notify when transfers finish">
            <Toggle label="Notify when transfers finish" on={s().notify} onChange={(v) => save({ notify: v })} />
          </Row>
        </section>

        <section class="card scard">
          <h3>Speed</h3>
          <Row title="Transfers at once per phone" hint="Files queue behind these. MTP moves one file at a time, so more mainly helps with many small files.">
            <div class="range">
              <input type="range" min="1" max="8" value={s().maxActive} onChange={(e) => save({ maxActive: Number(e.currentTarget.value) })} aria-label="Transfers at once" />
              <span class="mono">{s().maxActive}</span>
            </div>
          </Row>
          <Row title="Chunk size" hint="Bigger chunks are faster on USB 3; smaller ones pause and resume sooner.">
            <select class="select" value={String(s().chunkMiB)} onChange={(e) => save({ chunkMiB: Number(e.currentTarget.value) })}>
              <For each={CHUNKS}>{(c) => <option value={String(c)}>{c} MiB</option>}</For>
            </select>
          </Row>
          <Row title="Take over the phone from Photos & Image Capture" hint="macOS camera helpers grab Android phones; TriDroid quits them so it can connect.">
            <Toggle label="Release camera helpers automatically" on={s().releaseClaimers} onChange={(v) => save({ releaseClaimers: v })} />
          </Row>
        </section>

        <section class="card scard">
          <h3>About</h3>
          <Row title={`TriDroid ${APP_VERSION}`} hint={`Fast Android file transfer over USB. Made by ${AUTHOR} · MIT licence.`}>
            <button class="btn" onClick={() => WailsBrowser.OpenURL(REPO_URL)}>View on GitHub</button>
          </Row>
        </section>
      </div>
    </>
  );
}
