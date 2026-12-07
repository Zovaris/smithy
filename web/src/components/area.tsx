import "./area.css";

// Area is a volume over time: a soft filled area with its line, errors as red bars at the foot
// (the only red on it), and the current value top right. values and errors are oldest first.
export function Area({ title, values, errors, now, unit = "", empty = "Nothing yet." }: {
  title: string; values: number[]; errors?: number[]; now?: string; unit?: string; empty?: string;
}) {
  const W = 240, H = 64, n = values.length;
  const max = Math.max(1, ...values);
  const x = (i: number) => (n < 2 ? W / 2 : (i / (n - 1)) * W);
  const y = (v: number) => H - 2 - (v / max) * (H - 6);
  const line = values.map((v, i) => (i ? "L" : "M") + x(i).toFixed(1) + " " + y(v).toFixed(1)).join(" ");
  const errs = (errors ?? []).reduce((a, b) => a + b, 0);
  const last = now ?? String(values[n - 1] ?? 0);
  return (
    <figure class="ar">
      <figcaption>
        <span>{title}</span>
        <span class="sp" />
        {!!errs && <span class="ar-err mono">{errs} failed</span>}
        <b class="mono">{last}</b>{unit && <span>{unit.trim()}</span>}
      </figcaption>
      {values.some((v) => v > 0) ? (
        <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={`${title}: ${last}${unit} now, up to ${max}${errs ? `, ${errs} failed` : ""}`}>
          <path class="ar-fill" d={`${line} L${W} ${H} L0 ${H} Z`} />
          <path class="ar-line" d={line} vector-effect="non-scaling-stroke" />
          {(errors ?? []).map((e, i) => e > 0 && <rect class="ar-bad" x={x(i) - 2} width="4" y={y(e)} height={H - y(e)} />)}
        </svg>
      ) : <p class="t3 ar-empty">{empty}</p>}
    </figure>
  );
}
