import { formatBytes, percent } from "../lib/format";

/** A ring showing how full a storage is. */
export default function StorageGauge(props: { capacity: number; free: number; size?: number }) {
  const size = () => props.size ?? 132;
  const used = () => Math.max(0, props.capacity - props.free);
  const pct = () => Math.round(percent(used(), props.capacity));
  const r = () => size() / 2 - 9;
  const circ = () => 2 * Math.PI * r();
  return (
    <div class="gauge" style={{ width: `${size()}px`, height: `${size()}px` }}>
      <svg width={size()} height={size()} viewBox={`0 0 ${size()} ${size()}`} aria-hidden="true">
        <circle cx={size() / 2} cy={size() / 2} r={r()} class="gauge-track" />
        <circle
          cx={size() / 2} cy={size() / 2} r={r()} class="gauge-fill"
          classList={{ warn: pct() >= 90 }}
          stroke-dasharray={`${(circ() * pct()) / 100} ${circ()}`}
          transform={`rotate(-90 ${size() / 2} ${size() / 2})`}
        />
      </svg>
      <div class="gauge-label">
        <strong>{pct()}%</strong>
        <span>{`${formatBytes(props.free)} free`}</span>
      </div>
    </div>
  );
}
