/** Horizontal progress bar; state picks the colour. */
export default function ProgressBar(props: { value: number; state?: string; indeterminate?: boolean }) {
  return (
    <div
      class="progress"
      classList={{ paused: props.state === "paused", failed: props.state === "failed", indeterminate: !!props.indeterminate }}
      role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(props.value)}
    >
      <i style={{ width: `${Math.min(100, Math.max(0, props.value))}%` }} />
    </div>
  );
}
