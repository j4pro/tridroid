import { Show } from "solid-js";
import { Cable, Lock, Smartphone, TriangleAlert, Usb } from "lucide-solid";
import type { Device } from "../stores/types";
import { api } from "../lib/api";

function Steps() {
  return (
    <ol class="steps">
      <li><span class="step-n">1</span><div><strong>Plug in your phone</strong><span class="muted">Use a USB-C cable. USB 3 cables are much faster.</span></div></li>
      <li><span class="step-n">2</span><div><strong>Unlock it</strong><span class="muted">Android hides your files while the screen is locked.</span></div></li>
      <li><span class="step-n">3</span><div><strong>Choose “File transfer”</strong><span class="muted">Pull down the notifications, tap the USB one (“Charging via USB”) and pick File transfer — on some phones it's called “File transfer / Android Auto”.</span></div></li>
    </ol>
  );
}

/** Shown when there is no ready phone: explains exactly what to do next. */
export default function Connect(props: { device: Device | undefined }) {
  const icon = () => {
    switch (props.device?.state) {
      case "locked": return <Lock size={34} />;
      case "charging-only": return <Usb size={34} />;
      case "busy": case "error": return <TriangleAlert size={34} />;
      default: return <Smartphone size={34} />;
    }
  };
  return (
    <div class="connect">
      <div class="connect-art">{icon()}</div>
      <Show
        when={props.device}
        fallback={
          <>
            <h2>Connect your Android phone</h2>
            <p class="muted">TriDroid talks to your phone over USB — no app to install, no developer settings.</p>
            <Steps />
            <p class="faint connect-hint"><Cable size={14} /> Waiting for a phone…</p>
          </>
        }
      >
        {(d) => (
          <>
            <h2>{d().name || d().model || "Your phone"} is connected</h2>
            <p class="connect-msg">{d().message || "Getting ready…"}</p>
            <Show when={d().state !== "connecting"}>
              <button class="btn" onClick={() => api.devices.Refresh(d().id)}>Try again</button>
            </Show>
            <Show when={d().state === "locked" || d().state === "charging-only" || d().state === "error"}>
              <Steps />
            </Show>
          </>
        )}
      </Show>
    </div>
  );
}
