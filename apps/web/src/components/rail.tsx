import { useMemo, useState } from "preact/hooks";
import { parse, short, totals, type Comment, type File } from "../lib/diff";
import { Button } from "@zovaris/sephiro/button";
import { Icon } from "@zovaris/sephiro/icon";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/icon.css";
import "@zovaris/sephiro/css/textarea.css";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { href } from "../lib/router";
import { strays } from "../lib/strays";
import { origin, originLabel } from "../lib/origin";
import { ago, kindOf, type Dec, type Diff, type Sess } from "../lib/store";
import { label, St, split } from "./ui";
import "../enter.css";
import "./rail.css";

function Note({ c, onDrop }: { c: Comment; onDrop: () => void }) {
  return (
    <div class="cm">
      {c.text}
      <br />
      <span class="t3">You · sent with the next message · </span>
      <Button variant="quiet" size="sm" onClick={onDrop}>
        Remove
      </Button>
    </div>
  );
}

function FileDiff({
  f,
  comments,
  onComment,
  onDrop,
}: {
  f: File;
  comments: Comment[];
  onComment: (c: Comment) => void;
  onDrop: (c: Comment) => void;
}) {
  const [at, setAt] = useState(0);
  const [text, setText] = useState("");
  const save = () => {
    if (text.trim()) onComment({ path: f.path, line: at, text: text.trim() });
    setAt(0);
    setText("");
  };
  return (
    <div class="diff">
      {f.lines.map((l) => {
        const mine = comments.filter((c) => c.path === f.path && c.line === l.n && l.t !== "del");
        const cls = { hunk: "h", add: "ad", del: "dl", ctx: "" }[l.t];
        return (
          <>
            {l.t === "hunk" || l.t === "del" ? (
              <div class={"l " + cls}>
                <span class="ln">{l.t === "hunk" ? "…" : l.n}</span>
                <span class="tx">{l.text}</span>
              </div>
            ) : (
              <button
                class={"l " + cls}
                onClick={() => setAt(l.n!)}
                aria-label={`Comment on line ${l.n}`}
                title="Comment on this line"
              >
                <span class="ln">{l.n}</span>
                <span class="tx">{l.text}</span>
              </button>
            )}
            {mine.map((c) => (
              <Note c={c} onDrop={() => onDrop(c)} />
            ))}
            {at !== 0 && at === l.n && l.t !== "del" && (
              <div class="cm">
                <Textarea
                  size="sm"
                  value={text}
                  onInput={(e) => setText(e.currentTarget.value)}
                  placeholder={`Comment on line ${at}`}
                  aria-label={`Comment on ${f.path} line ${at}`}
                  ref={(t) => t?.focus()}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) save();
                    if (e.key === "Escape") setAt(0);
                  }}
                />
                <div class="btns">
                  <Button variant="primary" size="sm" onClick={save} disabled={!text.trim()}>
                    Add comment
                  </Button>
                  <Button variant="quiet" size="sm" onClick={() => setAt(0)}>
                    Cancel
                  </Button>
                </div>
              </div>
            )}
          </>
        );
      })}
    </div>
  );
}

// Changes is the session's working-tree diff after its last turn. Click a line to comment; the
// comments go in front of your next message.
export function Changes({
  diff,
  comments,
  onComment,
  onDrop,
}: {
  diff?: Diff;
  comments: Comment[];
  onComment: (c: Comment) => void;
  onDrop: (c: Comment) => void;
}) {
  const files = useMemo(() => parse(diff?.patch ?? ""), [diff?.patch]);
  const [open, setOpen] = useState<string | null>(null);
  const t = totals(files);
  const cur = open ?? files[0]?.path;
  return (
    <section aria-label="Changes">
      <h3 class="lg-h">
        Files
        <span class="sp" />
        {!!files.length && (
          <span class="n">
            <span class="plus">+{t.add}</span>
            {!!t.del && (
              <>
                {" "}
                <span class="minus">−{t.del}</span>
              </>
            )}
          </span>
        )}
      </h3>
      <div class="card">
        {!files.length && <p class="hint">No changes in this session's folder yet. They show after each turn.</p>}
        {files.map((f) => (
          <>
            <button
              class="file"
              aria-expanded={cur === f.path}
              onClick={() => setOpen(cur === f.path ? "" : f.path)}
              title={f.path}
            >
              <Icon name="down" />
              <span class="n">{short(f.path)}</span>
              <span class="plus">+{f.add}</span>
              {!!f.del && <span class="minus">−{f.del}</span>}
            </button>
            {cur === f.path && <FileDiff f={f} comments={comments} onComment={onComment} onDrop={onDrop} />}
          </>
        ))}
        {diff?.truncated && (
          <p class="hint">
            The diff is cut at 64 KB. Run <code>git diff</code> in the folder for the rest.
          </p>
        )}
      </div>
    </section>
  );
}

export function Decisions({ list: all, cur, sessions }: { list: Dec[]; cur: string; sessions: Record<string, Sess> }) {
  const other = strays(all);
  const list = all.filter((d) => d.session === cur);
  const open = list.filter((d) => d.answer == null);
  const done = list
    .filter((d) => d.answer != null)
    .slice(-3)
    .reverse();
  return (
    <section aria-label="Decisions">
      <SectionHeader title="Decisions" meta={`${open.length} open`} />
      <div class="card">
        {!list.length && <p class="hint">Nothing waits on this session.</p>}
        {[...open, ...done].map((d) => {
          const q = split(d.question);
          const sn = sessions[d.session];
          return (
            <a class="row2" href={sn ? href({ name: "session", id: sn.id }) : "#/decisions"}>
              <div class="top2">
                <St s={d.answer == null ? "needs_you" : "idle"} word={d.answer == null ? undefined : "answered"} />
                <span class="sp" />
                <span class="mono t3">{ago(d.asked)}</span>
              </div>
              <span class={d.answer == null ? "" : "t2"}>
                {q.code ? <code>{q.code}</code> : q.title}
                {d.answer != null && ": " + label(d.answer)}
              </span>
              {sn && <span class="t3 small">{sn.title}</span>}
            </a>
          );
        })}
      </div>
      {!!other.length && (
        <>
          <SectionHeader title="Other decisions" meta={`${other.length} open`} />
          <div class="card">
            {other.map((d) => {
              const q = split(d.question);
              const from = origin(d, sessions, cur);
              return (
                <a class="row2" href={from ? href({ name: "session", id: from.id }) : "#/decisions"}>
                  <div class="top2">
                    <St s="needs_you" />
                    <span class="sp" />
                    <span class="mono t3">{ago(d.asked)}</span>
                  </div>
                  <span>{q.code ? <code>{q.code}</code> : q.title}</span>
                  <span class="t3 small">{from ? "from " + originLabel(from) : kindOf(d)}</span>
                </a>
              );
            })}
          </div>
        </>
      )}
    </section>
  );
}
