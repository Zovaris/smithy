// Snip is a block of code in an answer: its language, a copy button, and a diff in its colours.
import { I } from "../kit/ui";
import { highlight } from "../lib/askview";
import { copyText } from "../lib/copy";
import "./snip.css";

export function Snip({ code, lang = "" }: { code: string; lang?: string }) {
  const diff = /^(diff|patch)$/.test(lang);
  return (
    <div class="snip">
      <header>
        <span class="snip-l">{lang || "text"}</span>
        <span class="sp" />
        <button type="button" class="ib s" aria-label="Copy the code" title="Copy" onClick={() => copyText(code)}>
          <I n="copy" z={14} />
        </button>
      </header>
      <pre>
        {diff
          ? highlight(code, lang).map((l) => <span class={`snip-d ${l[0]?.k ?? ""}`}>{l[0]?.t + "\n"}</span>)
          : code}
      </pre>
    </div>
  );
}
