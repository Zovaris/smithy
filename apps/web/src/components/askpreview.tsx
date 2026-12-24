// The ask card's preview pane: an option's markdown, with fenced code and diffs highlighted and
// standalone image lines (![alt](path)) loaded through the session's authenticated image endpoint.
import { useEffect, useState } from "preact/hooks";
import { highlight, pieces } from "../lib/askview";
import { imageURL } from "../lib/images";
import { Md } from "./md";

function Img({ sid, dir, src, alt }: { sid: string; dir: string; src: string; alt: string }) {
  const [url, setUrl] = useState("");
  useEffect(() => {
    if (!sid || /^[a-z]+:/i.test(src)) return;
    const abs = src.startsWith("/") ? src : dir.replace(/\/$/, "") + "/" + src.replace(/^\.\//, "");
    imageURL(sid, abs).then(setUrl, () => setUrl(""));
  }, [sid, dir, src]);
  return url ? <img src={url} alt={alt} /> : <p class="noimg">{alt || src}</p>;
}

export default function Preview({ text, sid, dir }: { text: string; sid: string; dir: string }) {
  if (!text.trim()) return <p class="noimg">No preview for this option.</p>;
  return (
    <div class="pv">
      {pieces(text).map((p) =>
        p.t === "md" ? (
          <Md text={p.text} />
        ) : p.t === "img" ? (
          <Img sid={sid} dir={dir} src={p.src} alt={p.alt} />
        ) : (
          <pre class="hl">
            {highlight(p.code, p.lang).map((l) => (
              <div>{l.length ? l.map((t) => (t.k ? <span class={"q-" + t.k}>{t.t}</span> : t.t)) : " "}</div>
            ))}
          </pre>
        ),
      )}
    </div>
  );
}
