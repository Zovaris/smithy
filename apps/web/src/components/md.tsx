import type { ComponentChildren } from "preact";
import { createContext } from "preact";
import { lazy, memo, Suspense } from "preact/compat";
import { useContext, useRef } from "preact/hooks";
import { safeHref } from "../lib/href";
import { mentions } from "../lib/jump";
import { I } from "../kit/ui";
import { Snip } from "./snip";
import "./md.css";

// A runnable block (```bash run) loads its Run / Edit / Dismiss card on first use (ADR 0011).
const RunBlock = lazy(() => import("./runblock"));

// Md renders the markdown agents and plans write (headings, paragraphs, - and 1. lists with
// [ ] and [x] items, > quotes, tables, --- rules, ``` fences, **bold**, *italics*, `code` and
// links) as elements, never as HTML, so the text cannot inject markup. A link opens only when it
// is http, https or mailto, in a new tab without access to this page.

export { safeHref };

function link(text: ComponentChildren, u: string): ComponentChildren {
  const href = safeHref(u);
  return href ? (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {text}
    </a>
  ) : (
    <span>{text}</span>
  );
}

const INLINE =
  /`([^`]+)`|\*\*(.+?)\*\*|__(.+?)__|(?<![\w*])\*(?![\s*])(.+?)(?<![\s*])\*(?![\w*])|(?<![\w_])_(?![\s_])(.+?)(?<![\s_])_(?![\w_])|\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)|<(https?:\/\/[^>\s]+)>/g;

// Known, when provided, says which paths are real in this session: a plain-text path:line naming
// one renders as a link that opens it in /files (data-path and data-line; the host handles the
// click). Without it, or for any other path, the text stays plain.
export const Known = createContext<((path: string) => boolean) | null>(null);

// linked is t with each path:line that known accepts as a link; any other text stays a string.
export function linked(t: string, known: ((path: string) => boolean) | null): ComponentChildren[] {
  if (!known) return [t];
  const out: ComponentChildren[] = [];
  let last = 0;
  for (const m of mentions(t)) {
    if (!known(m.path)) continue;
    out.push(t.slice(last, m.at));
    out.push(
      <span class="md-jump" role="link" tabIndex={0} title="Open in Files" data-path={m.path} data-line={m.line}>
        {t.slice(m.at, m.end)}
      </span>,
    );
    last = m.end;
  }
  out.push(t.slice(last));
  return out;
}

function Plain({ t }: { t: string }) {
  return <>{linked(t, useContext(Known))}</>;
}

const plain = (t: string): ComponentChildren => (mentions(t).length ? <Plain t={t} /> : t);

export function inline(t: string): ComponentChildren[] {
  const out: ComponentChildren[] = [];
  const re = new RegExp(INLINE);
  let last = 0,
    m: RegExpExecArray | null;
  while ((m = re.exec(t))) {
    if (m.index > last) out.push(plain(t.slice(last, m.index)));
    if (m[1] != null) out.push(<code>{m[1]}</code>);
    else if (m[2] != null || m[3] != null) out.push(<strong>{inline(m[2] ?? m[3])}</strong>);
    else if (m[4] != null || m[5] != null) out.push(<em>{inline(m[4] ?? m[5])}</em>);
    else if (m[6] != null) out.push(link(inline(m[6]), m[7]));
    else out.push(link(m[8], m[8]));
    last = m.index + m[0].length;
  }
  if (last < t.length) out.push(plain(t.slice(last)));
  return out;
}

type Align = "left" | "center" | "right" | undefined;
export type Block = {
  t: "p" | "ul" | "ol" | "pre" | "h" | "quote" | "hr" | "table";
  lines: string[];
  run?: boolean;
  lang?: string;
  level?: number;
  rows?: string[][];
  align?: Align[];
  // A numbered list that goes on after something else starts at its own number.
  start?: number;
  // What stands under an item, by the item's place: a list inside it, a paragraph, a block of code.
  under?: Record<number, string[]>;
};

const HEAD = /^(#{1,6})\s+(.*?)\s*#*\s*$/;
const RULE = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/;
const SEP = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

// cells splits a table row on its pipes (a \| stays in the cell).
function cells(l: string): string[] {
  const s = l
    .trim()
    .replace(/^\|/, "")
    .replace(/(?<!\\)\|$/, "");
  return s.split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, "|"));
}

// scan reads lines into blocks. cutLine is the last complete blank line it reads at the top level
// (a fence runs across blank lines, so a blank inside one is no cut) after which the last block is
// not a list, and cutBlocks is how many blocks come before it. A table and a quote end at a blank
// line, but a list joins its next item across one, so a list is final only once a block that is not
// a list follows it. Past such a cut nothing can join the blocks before it, and nothing before it
// reads a line after it, so the blocks after it are the same as a parse that starts at the cut.
type Scan = { out: Block[]; cutLine: number; cutBlocks: number };

function scan(ls: string[]): Scan {
  const out: Block[] = [];
  let cutLine = -1,
    cutBlocks = 0,
    pad = 0,
    deep = 0;
  for (let i = 0; i < ls.length; i++) {
    const l = ls[i];
    const top = out[out.length - 1];
    const room = l.length - l.trimStart().length;
    if ((top?.t === "ul" || top?.t === "ol") && l.trim() && room >= pad + 2) {
      const all = (top.under ??= {});
      const k = top.lines.length - 1;
      if (!all[k]) deep = room;
      const into = (all[k] ??= []);
      const push = (x: string) => into.push(x.slice(Math.min(deep, x.length - x.trimStart().length)));
      if (into.length && !ls[i - 1].trim()) into.push("");
      push(l);
      if (l.trimStart().startsWith("```"))
        while (++i < ls.length) {
          push(ls[i]);
          if (ls[i].trimStart().startsWith("```")) break;
        }
      continue;
    }
    if (l.startsWith("```")) {
      const body: string[] = [];
      for (i++; i < ls.length && !ls[i].startsWith("```"); i++) body.push(ls[i]);
      const lang = l.slice(3).trim().split(/\s/)[0] || undefined;
      out.push({ t: "pre", lines: body, run: l.endsWith(" run") || undefined, lang });
      continue;
    }
    if (!l.trim()) {
      const last = out[out.length - 1];
      if (i < ls.length - 1 && last?.t !== "ul" && last?.t !== "ol") {
        cutLine = i;
        cutBlocks = out.length;
      }
      continue;
    }
    const h = HEAD.exec(l);
    if (h) {
      out.push({ t: "h", level: h[1].length, lines: [h[2]] });
      continue;
    }
    if (RULE.test(l)) {
      out.push({ t: "hr", lines: [] });
      continue;
    }
    if (l.includes("|") && SEP.test(ls[i + 1] ?? "") && ls[i + 1].includes("-")) {
      const rows = [cells(l)];
      const align: Align[] = cells(ls[i + 1]).map((c) =>
        c.startsWith(":") && c.endsWith(":")
          ? "center"
          : c.endsWith(":")
            ? "right"
            : c.startsWith(":")
              ? "left"
              : undefined,
      );
      for (i += 2; i < ls.length && ls[i].includes("|") && ls[i].trim(); i++) rows.push(cells(ls[i]));
      i--;
      out.push({ t: "table", lines: [], rows, align });
      continue;
    }
    const q = /^\s{0,3}> ?(.*)$/.exec(l);
    if (q) {
      const prev = out[out.length - 1];
      if (prev?.t === "quote" && /^\s{0,3}>/.test(ls[i - 1] ?? "")) prev.lines.push(q[1]);
      else out.push({ t: "quote", lines: [q[1]] });
      continue;
    }
    const ul = /^\s*[-*+] (.*)$/.exec(l),
      ol = /^\s*(\d+)[.)] (.*)$/.exec(l);
    const t = ul ? "ul" : ol ? "ol" : "p";
    const text = ul ? ul[1] : ol ? ol[2] : l;
    const prev = out[out.length - 1];
    if (prev && prev.t === t && (t !== "p" || ls[i - 1]?.trim())) prev.lines.push(text);
    else {
      pad = room;
      out.push(ol && +ol[1] !== 1 ? { t, lines: [text], start: +ol[1] } : { t, lines: [text] });
    }
  }
  return { out, cutLine, cutBlocks };
}

export function blocks(src: string): Block[] {
  return scan(src.replace(/\r/g, "").split("\n")).out;
}

// Stream is a reply parsed as it streams. done are the blocks before head, which no later text can
// change; open are the blocks after head, which a token re-parses. head is the text they come from.
export type Stream = { head: string; done: Block[]; open: Block[] };

// advance returns the stream for text, which is the previous text plus more (or, if it is not, a
// full parse). Its blocks are blocks(text), but only the text after the last cut is parsed.
export function advance(prev: Stream | undefined, text: string): Stream {
  const src = text.replace(/\r/g, "");
  const base = prev && src.startsWith(prev.head) ? prev : { head: "", done: [] as Block[], open: [] as Block[] };
  const ls = src.slice(base.head.length).split("\n");
  const r = scan(ls);
  if (r.cutLine < 0) return { head: base.head, done: base.done, open: r.out };
  let n = base.head.length;
  for (let k = 0; k <= r.cutLine; k++) n += ls[k].length + 1;
  return {
    head: src.slice(0, n),
    done: r.cutBlocks ? base.done.concat(r.out.slice(0, r.cutBlocks)) : base.done,
    open: r.out.slice(r.cutBlocks),
  };
}

// item is a list item; a [ ] or [x] start shows as an unchecked or checked mark.
function item(l: string, under?: string[], sid?: string) {
  const c = /^\[([ xX])\] (.*)$/.exec(l);
  const more = under && blocks(under.join("\n")).map((b) => block(b, sid));
  if (!c)
    return (
      <li>
        {inline(l)}
        {more}
      </li>
    );
  const done = c[1] !== " ";
  return (
    <li class="md-task">
      <span class={done ? "md-check on" : "md-check"} role="img" aria-label={done ? "done" : "not done"}>
        {done && <I n="check" z={12} />}
      </span>
      <div>
        {inline(c[2])}
        {more}
      </div>
    </li>
  );
}

export function block(b: Block, sid?: string): ComponentChildren {
  switch (b.t) {
    case "pre":
      return b.run && sid ? (
        <Suspense fallback={<pre>{b.lines.join("\n")}</pre>}>
          <RunBlock sid={sid} code={b.lines.join("\n")} />
        </Suspense>
      ) : (
        <Snip code={b.lines.join("\n")} lang={b.lang} />
      );
    case "h": {
      const H = `h${Math.min((b.level ?? 1) + 2, 6)}` as "h3";
      return <H class={"md-h md-h" + b.level}>{inline(b.lines[0])}</H>;
    }
    case "hr":
      return <hr />;
    case "quote":
      return <blockquote>{blocks(b.lines.join("\n")).map((x) => block(x, sid))}</blockquote>;
    case "table": {
      const [head, ...rows] = b.rows ?? [];
      const st = (i: number) => (b.align?.[i] ? { textAlign: b.align[i] } : undefined);
      return (
        <div class="md-table">
          <table>
            <thead>
              <tr>
                {head.map((c, i) => (
                  <th style={st(i)}>{inline(c)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr>
                  {head.map((_, i) => (
                    <td style={st(i)}>{inline(r[i] ?? "")}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    }
    case "p":
      return <p>{b.lines.flatMap((l, i) => (i ? [<br />, ...inline(l)] : inline(l)))}</p>;
    case "ul":
      return <ul>{b.lines.map((l, i) => item(l, b.under?.[i], sid))}</ul>;
    case "ol":
      return <ol start={b.start}>{b.lines.map((l, i) => item(l, b.under?.[i], sid))}</ol>;
  }
}

// Closed is one finished block. It is memoised on its block, so a streamed token re-renders none of
// the finished blocks, only the open ones.
const Closed = memo(function Closed({ b, sid }: { b: Block; sid?: string }) {
  return <>{block(b, sid)}</>;
});

// sid, when given, lets a runnable block run in that session. Its text streams: the finished
// blocks are kept in a ref between renders, and each render parses only the text after them.
export function Md({ text, sid }: { text: string; sid?: string }) {
  const ref = useRef<Stream | undefined>(undefined);
  const s = advance(ref.current, text);
  ref.current = s;
  return (
    <div class="md">
      {s.done.map((b) => (
        <Closed b={b} sid={sid} />
      ))}
      {s.open.map((b) => block(b, sid))}
    </div>
  );
}
