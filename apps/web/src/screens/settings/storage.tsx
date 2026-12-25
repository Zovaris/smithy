// Storage: what smithy keeps on disk, the clean actions, and each project's worktrees. Every delete
// asks once (a worktree with uncommitted changes twice) and says what it freed.
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, I, Row, Switch } from "../../kit/kit";
import { PROJECT } from "../../lib/projects";
import {
  blocked,
  bytes,
  clean,
  CLEAN,
  cleanAsk,
  freed,
  loadStorage,
  loadWorktrees,
  mergedOf,
  removeMerged,
  removeWorktree,
  setAutoRemove,
  sortRepos,
  type StorageFreed,
  type StoragePart,
  type StorageReport,
  type StorageRepo,
  type StorageWorktree,
  type StorageWorktrees,
} from "../../lib/storage";
import { plural } from "../../lib/text";
import { Ask, Pick, type Question, say, SRow, why } from "./parts";

const DAYS = [7, 30, 90, 365];
// What the count of each kind counts; the rest are files.
const UNIT: Record<string, [string, string]> = { sessions: ["session", "sessions"], plans: ["plan", "plans"] };

function current(): string {
  try {
    return localStorage.getItem(PROJECT) ?? "";
  } catch {
    return "";
  }
}

export default function Storage() {
  const [days, setDays] = useState(30);
  const [r, setR] = useState<StorageReport | null>(null);
  const [wt, setWt] = useState<StorageWorktrees | null>(null);
  const [err, setErr] = useState("");
  const [wErr, setWErr] = useState("");
  const [q, setQ] = useState<Question | null>(null);
  const loadR = () =>
    void loadStorage(days).then(
      (x) => (setR(x), setErr("")),
      (e) => setErr(why(e)),
    );
  const loadW = () =>
    void loadWorktrees().then(
      (x) => (setWt(x), setWErr("")),
      (e) => setWErr(why(e)),
    );
  useEffect(loadR, [days]);
  useEffect(loadW, []);
  const run = async (fn: () => Promise<StorageFreed>, what: string, trees = false, after?: (e: unknown) => boolean) => {
    try {
      say(freed(await fn(), what));
    } catch (e) {
      if (!after?.(e)) say("error: Could not delete: " + why(e));
    }
    loadR();
    if (trees) loadW();
  };
  const parts = r?.parts ?? [];
  const repos = sortRepos(wt?.repos ?? [], current());

  const part = (p: StoragePart, i: number) => {
    const question = r ? cleanAsk(p, r.prunable, r.days) : "";
    const meta = p.within
      ? "inside " + p.within
      : p.key === "sessions_archived"
        ? `${p.count ?? 0} sessions, ${r?.prunable ?? 0} older than ${days} days`
        : p.count
          ? plural(p.count, ...(UNIT[p.key] ?? ["file", "files"]))
          : "";
    return (
      <Row
        key={p.key}
        cls={p.clean ? undefined : "set-part"}
        lead={<i class={"dotc " + (p.within ? "set-inner" : "w" + ((i % 6) + 1))} />}
        t={p.label}
        d={meta || undefined}
        right={
          <>
            {p.clean === "sessions" && (
              <Pick
                menu
                label="Archived sessions older than"
                v={String(days)}
                of={DAYS.map((d) => [String(d), d + " days"])}
                set={(v) => setDays(Number(v))}
              />
            )}
            <span class="set-size">{bytes(p.bytes)}</span>
            <span class="set-slot">
              {p.clean && (
                <Btn
                  off={p.clean === "sessions" ? !r?.prunable : p.clean !== "vacuum" && !p.bytes}
                  on={() =>
                    setQ({
                      t: CLEAN[p.clean!] + ": " + p.label.toLowerCase(),
                      d: question || "This cannot be undone.",
                      verb: CLEAN[p.clean!],
                      yes: () =>
                        run(() => clean(p.clean!, p.clean === "sessions" ? days : undefined), p.label.toLowerCase()),
                    })
                  }
                >
                  {CLEAN[p.clean]}
                </Btn>
              )}
            </span>
          </>
        }
      />
    );
  };

  const worktree = (repo: StorageRepo, w: StorageWorktree) => {
    const name = w.branch || w.path.split("/").pop() || w.path;
    const reason = blocked(w);
    const rm = (force: boolean) =>
      run(
        () => removeWorktree(repo.repo, w.path, force),
        "worktree " + name,
        true,
        (e) => {
          if (!why(e).includes("uncommitted")) return false;
          setTimeout(dirty, 0);
          return true;
        },
      );
    const dirty = () =>
      setQ({
        t: "Delete " + name + " anyway?",
        d: "Its uncommitted changes will be lost.",
        verb: "Delete anyway",
        yes: () => rm(true),
      });
    const ask = () =>
      setQ({
        t: "Delete worktree " + name + "?",
        d: w.dirty ? "It has uncommitted changes. The branch stays." : "The branch stays.",
        verb: "Delete",
        yes: () => (w.dirty ? void setTimeout(dirty, 0) : rm(false)),
      });
    return (
      <Row
        key={w.path}
        cls="set-wt"
        lead={
          <span class="ic">
            <I n="fork" />
          </span>
        }
        t={name}
        d={
          <span class="set-wrap">
            <span class="cut" title={w.path}>
              {w.path}
            </span>
            {reason && <span>{reason}</span>}
          </span>
        }
        right={
          <>
            <span class="tagl">
              {w.kind !== "other" && <Badge>{w.kind}</Badge>}
              {w.pr ? (
                <Badge k={w.pr.state === "MERGED" ? "ok" : w.pr.state === "OPEN" ? "ember" : ""}>
                  {"#" + w.pr.number + " " + w.pr.state.toLowerCase()}
                </Badge>
              ) : (
                w.merged && <Badge k="ok">merged</Badge>
              )}
              {w.dirty && <Badge k="wait">uncommitted</Badge>}
            </span>
            <span class="set-size">{bytes(w.bytes)}</span>
            <Btn k="d" i="trash" label={"Delete worktree " + name} off={!!reason} on={ask} />
          </>
        }
      />
    );
  };

  const repo = (x: StorageRepo) => {
    const merged = mergedOf(x);
    const size = merged.reduce((n, w) => n + w.bytes, 0);
    const cur = current();
    const here = !!cur && (cur === x.repo || cur.startsWith(x.repo + "/"));
    return (
      <section class="box" key={x.repo}>
        <h2>
          {x.name}
          {here && <Badge>current</Badge>}
          <span class="set-note">
            {x.worktrees.length} worktree{x.worktrees.length === 1 ? "" : "s"},{" "}
            {bytes(x.worktrees.reduce((n, w) => n + w.bytes, 0))}
          </span>
          <span class="sp" />
          <Btn
            s
            off={!merged.length}
            on={() =>
              setQ({
                t: `Delete ${merged.length} merged worktree${merged.length === 1 ? "" : "s"}?`,
                d: `It frees ${bytes(size)}. The branches stay.`,
                verb: "Delete merged",
                yes: () => run(() => removeMerged(x.repo), "merged worktrees of " + x.name, true),
              })
            }
          >
            {"Delete all merged" + (merged.length ? " (" + merged.length + ")" : "")}
          </Btn>
        </h2>
        <div>
          {x.error && <p class="set-err">{x.error}</p>}
          {x.worktrees.map((w) => worktree(x, w))}
          {!x.error && !x.worktrees.length && <p class="set-none">No linked worktrees.</p>}
        </div>
      </section>
    );
  };

  const auto = (on: boolean) => {
    setWt(wt && { ...wt, auto: on });
    setAutoRemove(on).catch((e) => (say("error: " + why(e)), loadW()));
  };

  return (
    <>
      {err && (
        <p class="set-err" role="alert">
          Could not read the storage: {err}
        </p>
      )}
      <div id="set-disk">
        {!r && !err && <p class="set-none">Measuring the storage</p>}
        {r && (
          <>
            <div class="disk">
              <b>{bytes(r.total)}</b>
              <span class="t3" title={r.home}>
                in {r.home.replace(/^\/(Users|home)\/[^/]+/, "~")}
              </span>
              <div
                role="img"
                aria-label={
                  "Storage by kind: " +
                  parts
                    .filter((p) => !p.within)
                    .map((p) => p.label + " " + bytes(p.bytes))
                    .join(", ")
                }
              >
                {parts.map((p, i) =>
                  !p.within && p.bytes > 0 ? (
                    <i
                      class={"w" + ((i % 6) + 1)}
                      style={{ flexGrow: p.bytes }}
                      title={p.label + ", " + bytes(p.bytes)}
                    />
                  ) : null,
                )}
              </div>
            </div>
            <Box>{parts.map(part)}</Box>
          </>
        )}
      </div>
      <div id="set-worktrees">
        {wErr && (
          <p class="set-err" role="alert">
            Could not list the worktrees: {wErr}
          </p>
        )}
        {!wt && !wErr && <p class="set-none">Listing the worktrees</p>}
        {wt && (
          <>
            <Box t="Worktrees">
              <SRow t="Delete them after the merge" d="Only a clean one that no session works in.">
                <Switch label="Delete a worktree once its PR merges" on={wt.auto} set={auto} />
              </SRow>
              {!repos.length && (
                <p class="set-none">No git projects yet: worktrees of the projects smithy knows show here.</p>
              )}
            </Box>
            {repos.map(repo)}
          </>
        )}
      </div>
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
