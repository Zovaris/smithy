// The ledger kit for the flat pages (Stats, Usage, Board, Plans, Projects): the square status
// mark, the dot meter and the dot-matrix chart. Loaded with those pages, never on first paint.
import "./ledger.css";
import { filled } from "../lib/ledger";

// Mk is a status mark alone (run, need, done, fail, idle); its word sits beside it.
export const Mk = ({ c }: { c: string }) => <i class={"mk " + c} aria-hidden="true" />;

// Meter is a row of n square dots, a share v (0 to 1) of them lit; tone colours the lit ones.
export function Meter({
  v,
  n = 20,
  tone = "",
  tall = false,
}: {
  v: number;
  n?: number;
  tone?: string;
  tall?: boolean;
}) {
  return (
    <i
      class={"dm" + (tone ? " " + tone : "") + (tall ? " tall" : "")}
      style={{ "--n": n, "--k": filled(v, n) }}
      aria-hidden="true"
    />
  );
}

// Dots is a dot-matrix chart: one column per value, one square per unit up to rows (a column over
// it is scaled down), the empty places as stipple. hot marks columns drawn in ember; bad is how
// many of a column's units failed, drawn red on its top.
export function Dots({
  values,
  rows = 9,
  label,
  hot = [],
  bad = [],
  fill = false,
}: {
  values: number[];
  rows?: number;
  label: string;
  hot?: number[];
  bad?: number[];
  fill?: boolean;
}) {
  const S = 8,
    G = 4,
    n = values.length,
    W = n * (S + G) - G,
    H = rows * (S + G) - G;
  const max = Math.max(rows, ...values);
  const cells = [];
  for (let x = 0; x < n; x++) {
    const v = Math.round((values[x] / max) * rows) || (values[x] > 0 ? 1 : 0);
    const b = bad[x] ? Math.max(1, Math.round((bad[x] / max) * rows)) : 0;
    for (let y = 0; y < rows; y++)
      cells.push(
        <rect
          x={x * (S + G)}
          y={H - S - y * (S + G)}
          width={S}
          height={S}
          rx="1"
          class={y < v ? (y >= v - b ? "bad" : hot[x] ? "hot" : "ink") : "bg"}
        />,
      );
  }
  return (
    <svg
      class={"dots" + (fill ? " fill" : "")}
      width={W}
      height={H}
      viewBox={`0 0 ${W} ${H}`}
      role="img"
      aria-label={label}
    >
      {cells}
    </svg>
  );
}

// Spark is a small dot strip: one column per day, up to three squares tall (two units a square),
// the last days in ember when they ran hot.
export function Spark({ values, label }: { values: number[]; label: string }) {
  const cells = [];
  for (let x = 0; x < values.length; x++) {
    const v = Math.ceil(values[x] / 2);
    for (let y = 0; y < 3; y++)
      cells.push(
        <rect
          x={x * 6}
          y={14 - y * 6}
          width="4"
          height="4"
          rx=".5"
          class={v > y ? (x > values.length - 3 && values[x] > 4 ? "hot" : "ink") : "bg"}
        />,
      );
  }
  return (
    <svg
      class="dots spark"
      width={values.length * 6 - 2}
      height="18"
      viewBox={`0 0 ${values.length * 6 - 2} 18`}
      role="img"
      aria-label={label}
    >
      {cells}
    </svg>
  );
}
