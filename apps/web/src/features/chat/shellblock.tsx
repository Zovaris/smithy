// What `!command` ran in the chat: the command and how it went on one line, its output under it.
import { I } from "../../kit/kit";
import type { Shell } from "../../lib/store";
import "./shellblock.css";

// A long output stays folded until it is asked for.
export const FOLD = 20;

export const took = (ms = 0) =>
  ms < 1000
    ? ms + "ms"
    : ms < 60000
      ? (ms / 1000).toFixed(1) + "s"
      : Math.floor(ms / 60000) + "m" + Math.round((ms % 60000) / 1000) + "s";

export default function ShellBlock({ x }: { x: Shell }) {
  const bad = !!(x.error || x.code) && x.error !== "stopped";
  const n = x.lines.length;
  return (
    <details class="tools sh" open={n <= FOLD}>
      <summary aria-label={"Terminal: " + x.cmd}>
        <I n="chev" z={14} />
        <code class="cut">{x.cmd}</code>
        <span class={bad ? "bad" : "t3"}>{x.error || (x.code ? `failed with ${x.code}` : "done")}</span>
        <span class="t3">
          {took(x.took_ms)}
          {n > FOLD ? `, ${n} lines` : ""}
        </span>
      </summary>
      <pre class="shb">
        {n
          ? x.lines.map((l, i) => (
              <span key={i} class={l.err ? "shb-e" : ""}>
                {l.text + "\n"}
              </span>
            ))
          : "It printed nothing"}
      </pre>
    </details>
  );
}
