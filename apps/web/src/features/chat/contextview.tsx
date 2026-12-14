import { Dialog } from "@zovaris/sephiro/dialog";
import { MetadataList } from "@zovaris/sephiro/metadata-list";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/metadata-list.css";
import { hit, kilo, pct, type Ctx, type Report } from "../../lib/context";
import { rows } from "../../lib/ctxparts";
import type { Cache } from "../../lib/store";
import "./contextview.css";

// ContextView is /context: used of window, a one-hue bar of the window where only the largest
// category stands out, then model, cache hit and one legend row per category.
export default function ContextView({
  c,
  cache,
  report,
  onClose,
}: {
  c?: Ctx;
  cache?: Cache;
  report?: Report | null;
  onClose: () => void;
}) {
  const w = report?.window ?? 0,
    used = c?.used ?? report?.used ?? 0,
    est = c ? !!c.est : !!report?.estimated;
  const list = report ? rows(report, used, w, est) : [];
  let alt = 0;
  const shade = list.map((r) => r.kind ?? (r.big ? "big" : alt++ % 2 ? "b" : "a"));
  const h = hit(cache);
  return (
    <Dialog open onClose={onClose} title="Context" keys={[{ key: "esc", label: "close" }]}>
      <div class="cview">
        {report === undefined && <p class="t3">Reading context…</p>}
        {report === null && <p class="t3">The daemon did not answer for this session's context.</p>}
        {report && (
          <>
            <div class="kv">
              <b class="mono">
                {used ? (est ? "~" : "") + kilo(used) : "—"}
                {w ? " of " + kilo(w) : ""}
                <span class="t3"> tokens</span>
              </b>
              <b class="mono">{used && w ? pct(used, w) + "%" : ""}</b>
            </div>
            {w > 0 && (
              <div
                class="seg-bar"
                role="img"
                aria-label={list.map((r) => `${r.name} ${r.pct}`).join(", ") || "context used"}
              >
                {list.length ? (
                  list.map((r, i) => <span class={shade[i]} style={{ flexGrow: r.tokens }} />)
                ) : (
                  <span class="big" style={{ flexGrow: used }} />
                )}
                {!list.length && <span class="free" style={{ flexGrow: Math.max(0, w - used) }} />}
              </div>
            )}
            {(report.model || h != null || report.limit_from) && (
              <MetadataList
                size="sm"
                items={[
                  ...(report.model ? [{ label: "Model", value: <span class="mono">{report.model}</span> }] : []),
                  ...(h != null ? [{ label: "Cache hit", value: <span class="mono">{h}%</span> }] : []),
                  ...(report.limit_from && w
                    ? [
                        {
                          label: "Context limit",
                          value: <span class="mono">{kilo(w) + " (" + report.limit_from + ")"}</span>,
                        },
                      ]
                    : []),
                ]}
              />
            )}
            {!!list.length && (
              <table>
                <caption>Prompt contents{est || report.estimated ? " (estimated)" : " (categories estimated)"}</caption>
                <tbody>
                  {list.map((r, i) => (
                    <tr class={r.big ? "big" : r.kind ? "dim" : ""}>
                      <th scope="row">
                        <i class={shade[i]} aria-hidden="true" />
                        {r.name}
                      </th>
                      <td class="mono">{kilo(r.tokens)}</td>
                      <td class="mono t3">{r.pct}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </>
        )}
      </div>
    </Dialog>
  );
}
