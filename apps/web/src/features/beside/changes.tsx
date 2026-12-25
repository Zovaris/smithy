// What the session changed after its last turn, and its pull request. A click on a line leaves a
// note there; the notes go with the next message.
import { useMemo, useState } from "preact/hooks";
import { Btn, Empty, Fold, Grp, I, Row } from "../../kit/kit";
import { addNote, dropNote, notesOf } from "../../lib/chatstate";
import { type Comment, type File, parse, short, totals } from "../../lib/diff";
import { safeHref } from "../../lib/href";
import { openCommits, openFiles, openPR } from "../../lib/jump";
import type { PR, Sess, Store } from "../../lib/store";
import { Pic } from "./about";

const CHECKS: Record<string, string> = {
  failing: "checks failed",
  pending: "checks running",
  ok: "checks passed",
};
const line = (p: PR) => [p.draft ? "Draft" : "Open", CHECKS[p.checks ?? ""]].filter(Boolean).join(", ");

export function Changes({ store, s }: { store: Store; s: Sess }) {
  const diff = store.diffs[s.id];
  const c = store.changes?.[s.id];
  const files = useMemo(() => parse(diff?.patch ?? ""), [diff?.patch]);
  const [open, setOpen] = useState<string>();
  const cur = open ?? files[0]?.path;
  const t = totals(files);
  const mine = (c?.mine ?? []).filter((p) => p.number !== c?.pr?.number);
  const notes = notesOf(s.id);
  return (
    <>
      {files.length ? (
        <div class="nums">
          <span>
            <b>
              <em>+{t.add}</em>
            </b>
            added
          </span>
          <span>
            <b>
              <s>−{t.del}</s>
            </b>
            removed
          </span>
          <span>
            <b>{files.length}</b>
            {files.length === 1 ? "file" : "files"}
          </span>
        </div>
      ) : (
        <Empty i="file" t="No changes yet" d="What it changes in the folder shows here after each turn." />
      )}
      {c?.pr && (
        <Grp t="Pull request">
          <Row
            lead={<Pic n="merge" />}
            t={`${c.pr.number} ${c.pr.title}`}
            d={line(c.pr)}
            on={() => openPR(s.id)}
            right={
              <a
                class="btn sm g sq"
                href={safeHref(c.pr.url)}
                target="_blank"
                rel="noreferrer"
                aria-label="Open it on GitHub"
                title="Open it on GitHub"
              >
                <I n="out" z={15} />
              </a>
            }
          />
        </Grp>
      )}
      {!!files.length && (
        <Grp
          t="Files"
          r={
            <Btn s k="g" i="full" on={() => openPR(s.id)}>
              Open big
            </Btn>
          }
        >
          {files.map((f) => (
            <div key={f.path} class="bs-file">
              <button
                type="button"
                class="row go"
                aria-expanded={cur === f.path}
                title={f.path}
                onClick={() => setOpen(cur === f.path ? "" : f.path)}
              >
                <Pic n="file" />
                <span class="tx">
                  <b class="cut">{short(f.path)}</b>
                </span>
                <span class="rt bs-n">
                  <em>+{f.add}</em>
                  {!!f.del && <s>−{f.del}</s>}
                  <I n="chev" z={14} />
                </span>
              </button>
              <Fold open={cur === f.path}>
                <Diff
                  f={f}
                  notes={notes.filter((n) => n.path === f.path)}
                  add={(n) => addNote(s.id, n)}
                  drop={(n) => dropNote(s.id, n)}
                />
              </Fold>
            </div>
          ))}
          {diff?.truncated && <p class="nil">Only the first 64 KB are here. Open it big to see the rest.</p>}
        </Grp>
      )}
      <Grp t="In the project">
        <Row lead={<Pic n="folder" />} t="Files" d="Read what is in the folder" on={() => openFiles(s.id)} />
        <Row lead={<Pic n="commit" />} t="Commits" d={c?.branch ?? "The history"} on={() => openCommits(s.id)} />
        {!c?.pr && (
          <Row lead={<Pic n="merge" />} t="Pull requests" d="The branch against its base" on={() => openPR(s.id)} />
        )}
      </Grp>
      {!!mine.length && (
        <Grp t="Your other open pull requests">
          {mine.slice(0, 3).map((p) => (
            <Row
              key={p.number}
              lead={<Pic n="merge" />}
              t={`${p.number} ${p.title}`}
              d={line(p)}
              href={safeHref(p.url)}
            />
          ))}
        </Grp>
      )}
    </>
  );
}

const SIGN = { add: "+", del: "-", ctx: " ", hunk: "…" };
type DiffP = { f: File; notes: Comment[]; add: (c: Comment) => void; drop: (c: Comment) => void };
function Diff({ f, notes, add, drop }: DiffP) {
  const [at, setAt] = useState(-1);
  const [t, setT] = useState("");
  return (
    <div class="diff" role="group" aria-label={"Changes in " + f.path}>
      {f.lines.map((l, i) => {
        // The first part needs no line to divide it from another.
        if (!i && l.t === "hunk" && !l.text.replace(/^@@[^@]*@@ ?/, "")) return null;
        const here = l.t === "add" || l.t === "ctx" ? notes.filter((n) => n.line === l.n) : [];
        const body = (
          <>
            <i>{SIGN[l.t]}</i>
            {(l.t === "hunk" ? l.text.replace(/^@@[^@]*@@ ?/, "") : l.text.slice(1)) || " "}
          </>
        );
        return (
          <>
            {l.t === "hunk" || l.t === "del" ? (
              <div class={l.t}>{body}</div>
            ) : (
              <button
                type="button"
                class={l.t === "add" ? "add" : ""}
                aria-label={`Line ${l.n}, add a note`}
                title="Add a note"
                onClick={() => (setAt(at === i ? -1 : i), setT(""))}
              >
                {body}
              </button>
            )}
            {here.map((n) => (
              <div class="cnote">
                <I n="chat" z={14} />
                <span>{n.text}</span>
                <button type="button" aria-label="Remove the note" title="Remove the note" onClick={() => drop(n)}>
                  <I n="x" z={13} />
                </button>
              </div>
            ))}
            {at === i && (
              <form
                class="cnote"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (t.trim()) add({ path: f.path, line: l.n!, text: t.trim() });
                  setAt(-1);
                }}
              >
                <input
                  ref={(e) => void (e && !e.dataset.on && ((e.dataset.on = "1"), e.focus({ preventScroll: true })))}
                  placeholder="What should change here?"
                  aria-label={`Note on ${f.path}, line ${l.n}`}
                  value={t}
                  onInput={(e) => setT(e.currentTarget.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Escape") (e.preventDefault(), e.stopPropagation(), setAt(-1));
                  }}
                />
                <button type="submit" class="btn sm p" disabled={!t.trim()}>
                  Add
                </button>
              </form>
            )}
          </>
        );
      })}
    </div>
  );
}
