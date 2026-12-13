import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Checkbox } from "@zovaris/sephiro/checkbox";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/checkbox.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import { useEffect, useState } from "preact/hooks";
import { G } from "../components/glyphs";
import { Loading } from "../components/loading";
import { getJSON } from "../lib/client";
import { PROJECT } from "../lib/projects";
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
  missing,
  olderServer,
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
} from "../lib/storage";
import "./storage.css";

const msg = (e: unknown) => String((e as Error)?.message ?? e);
const DAYS = [7, 30, 90, 365].map((d) => ({ value: String(d), label: d + " days" }));

function current(): string {
  try {
    return localStorage.getItem(PROJECT) ?? "";
  } catch {
    return "";
  }
}

// Ask is the one question a delete asks, in place of the row's action.
function Ask({
  q,
  verb,
  busy,
  onYes,
  onNo,
}: {
  q: string;
  verb: string;
  busy: boolean;
  onYes: () => void;
  onNo: () => void;
}) {
  return (
    <span class="sto-ask" role="group" aria-label={q}>
      <span class="t2 small">{q}</span>
      <Button size="sm" variant="danger-solid" loading={busy} onClick={onYes}>
        {verb}
      </Button>
      <Button size="sm" variant="quiet" onClick={onNo}>
        Keep
      </Button>
    </span>
  );
}

// Storage is Settings > Storage: what smithy keeps on disk, the clean actions, and each project's
// worktrees. Every delete asks once (a dirty worktree twice) and reports the space it freed.
export default function Storage({ onMsg }: { onMsg: (m: string) => void }) {
  const [days, setDays] = useState(30);
  const [r, setR] = useState<StorageReport | null>(null);
  const [wt, setWt] = useState<StorageWorktrees | null>(null);
  const [err, setErr] = useState("");
  const [wErr, setWErr] = useState("");
  const [ask, setAsk] = useState("");
  const [busy, setBusy] = useState("");
  const [old, setOld] = useState(false);
  const [version, setVersion] = useState("");
  const fail = (set: (m: string) => void) => (e: unknown) => (missing(e) ? setOld(true) : set(msg(e)));
  const loadR = () => void loadStorage(days).then((x) => (setR(x), setErr(""), setOld(false)), fail(setErr));
  const loadW = () => void loadWorktrees().then((x) => (setWt(x), setWErr("")), fail(setWErr));
  useEffect(
    () =>
      void getJSON<{ version?: string }>("/v1/state").then(
        (x) => setVersion(x?.version ?? ""),
        () => {},
      ),
    [],
  );
  useEffect(loadR, [days]);
  useEffect(loadW, []);
  const run = async (key: string, fn: () => Promise<StorageFreed>, what: string, after?: (e: unknown) => boolean) => {
    setBusy(key);
    try {
      onMsg(freed(await fn(), what));
      setAsk("");
    } catch (e) {
      if (!after?.(e)) {
        onMsg("Could not delete: " + msg(e));
        setAsk("");
      }
    }
    setBusy("");
    loadR();
    if (key.startsWith("wt:") || key.startsWith("merged:")) loadW();
  };

  const part = (p: StoragePart, i: number) => {
    const key = "part:" + p.key;
    const q = r ? cleanAsk(p, r.prunable, r.days) : "";
    const meta = p.within
      ? "inside " + p.within
      : p.key === "sessions_archived"
        ? (p.count ?? 0) + " · " + (r?.prunable ?? 0) + " older than " + days + " days"
        : p.count
          ? String(p.count)
          : "";
    return (
      <div class="kv sto-row" key={p.key}>
        <span class={"sto-dot sto-c" + (p.within ? "x" : i % 6)} aria-hidden="true" />
        <span class="sto-label">{p.label}</span>
        {meta && <span class="t3 small sto-meta">{meta}</span>}
        <span class="sp" />
        {ask === key && q ? (
          <Ask
            q={q}
            verb={CLEAN[p.clean!]}
            busy={busy === key}
            onNo={() => setAsk("")}
            onYes={() =>
              run(key, () => clean(p.clean!, p.clean === "sessions" ? days : undefined), p.label.toLowerCase())
            }
          />
        ) : (
          <>
            {p.clean === "sessions" && (
              <Select
                size="sm"
                ariaLabel="Archived sessions older than"
                value={String(days)}
                options={DAYS}
                onValueChange={(v) => setDays(Number(v))}
              />
            )}
            {p.clean && (
              <Button
                size="sm"
                variant="secondary"
                disabled={p.clean === "sessions" ? !r?.prunable : p.clean !== "vacuum" && !p.bytes}
                onClick={() => setAsk(key)}
              >
                {CLEAN[p.clean]}
              </Button>
            )}
          </>
        )}
        <span class="mono sto-size">{bytes(p.bytes)}</span>
      </div>
    );
  };

  const worktree = (repo: StorageRepo, w: StorageWorktree) => {
    const key = "wt:" + w.path;
    const name = w.branch || w.path.split("/").pop() || w.path;
    const why = blocked(w);
    const rm = (force: boolean) =>
      run(
        key,
        () => removeWorktree(repo.repo, w.path, force),
        "worktree " + name,
        (e) => (msg(e).includes("uncommitted") ? (setAsk("dirty:" + w.path), true) : false),
      );
    let act;
    if (ask === key)
      act = (
        <Ask
          q={w.dirty ? `Delete ${name}? It has uncommitted changes.` : `Delete worktree ${name}? The branch stays.`}
          verb="Delete"
          busy={busy === key}
          onNo={() => setAsk("")}
          onYes={() => (w.dirty ? setAsk("dirty:" + w.path) : rm(false))}
        />
      );
    else if (ask === "dirty:" + w.path)
      act = (
        <Ask
          q="Its uncommitted changes will be lost. Delete anyway?"
          verb="Delete anyway"
          busy={busy === key}
          onNo={() => setAsk("")}
          onYes={() => rm(true)}
        />
      );
    else
      act = (
        <IconButton
          label={"Delete worktree " + name}
          title={why || "Delete this worktree (the branch stays)"}
          disabled={!!why}
          onClick={() => setAsk(key)}
          icon={<G n="trash" />}
        />
      );
    return (
      <div class="kv sto-wt" key={w.path} aria-label={"Worktree " + name}>
        <span class="sto-wt-main">
          <span class="mono sto-branch" title={w.path}>
            {name}
          </span>
          <span class="t3 small sto-path" title={w.path}>
            {w.path}
          </span>
        </span>
        <span class="sto-tags">
          {w.kind !== "other" && (
            <Badge size="sm" variant="neutral">
              {w.kind}
            </Badge>
          )}
          {w.pr ? (
            <Badge
              size="sm"
              variant={w.pr.state === "MERGED" ? "success" : w.pr.state === "OPEN" ? "accent" : "neutral"}
            >
              #{w.pr.number} {w.pr.state.toLowerCase()}
            </Badge>
          ) : (
            w.merged && (
              <Badge size="sm" variant="success">
                merged
              </Badge>
            )
          )}
          {w.dirty && (
            <Badge size="sm" variant="warning">
              uncommitted
            </Badge>
          )}
          {why && <span class="t3 small">{why}</span>}
        </span>
        <span class="sp" />
        {act}
        <span class="mono sto-size">{bytes(w.bytes)}</span>
      </div>
    );
  };

  const repo = (x: StorageRepo, here: boolean) => {
    const merged = mergedOf(x);
    const key = "merged:" + x.repo;
    const size = merged.reduce((n, w) => n + w.bytes, 0);
    return (
      <div class="sto-repo" key={x.repo}>
        <div class="kv sto-repo-head">
          <span class="sto-label">{x.name}</span>
          {here && <span class="t3 small">current</span>}
          <span class="t3 small sto-meta">
            {x.worktrees.length} worktree{x.worktrees.length === 1 ? "" : "s"} ·{" "}
            {bytes(x.worktrees.reduce((n, w) => n + w.bytes, 0))}
          </span>
          <span class="sp" />
          {ask === key ? (
            <Ask
              q={`Delete ${merged.length} merged worktree${merged.length === 1 ? "" : "s"} (${bytes(size)})?`}
              verb="Delete merged"
              busy={busy === key}
              onNo={() => setAsk("")}
              onYes={() => run(key, () => removeMerged(x.repo), "merged worktrees of " + x.name)}
            />
          ) : (
            <Button size="sm" variant="secondary" disabled={!merged.length} onClick={() => setAsk(key)}>
              Delete all merged{merged.length ? " (" + merged.length + ")" : ""}
            </Button>
          )}
        </div>
        {x.error && <p class="hint">{x.error}</p>}
        {x.worktrees.map((w) => worktree(x, w))}
        {!x.error && !x.worktrees.length && <p class="hint sto-none">No linked worktrees.</p>}
      </div>
    );
  };

  const auto = async (on: boolean) => {
    setWt(wt && { ...wt, auto: on });
    await setAutoRemove(on).then(
      () => onMsg(""),
      (e) => (onMsg("error: " + msg(e)), loadW()),
    );
  };

  if (old)
    return (
      <p class="hint sto-old" id="set-storage" role="status">
        {olderServer(version)}
      </p>
    );
  const parts = r?.parts ?? [];
  const cur = current();
  const repos = sortRepos(wt?.repos ?? [], cur);
  return (
    <>
      <div id="set-storage">
        {err && <Notice variant="danger">Could not read the storage: {err}</Notice>}
        {!r && !err && <Loading page={false} label="Measuring the storage" />}
        {r && (
          <>
            <div class="sto-total">
              <span class="sto-big">{bytes(r.total)}</span>
              <span class="t3 small mono" title={r.home}>
                {r.home}
              </span>
            </div>
            <div
              class="sto-bar"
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
                !p.within && p.bytes > 0 && r.total > 0 ? (
                  <span class={"sto-c" + (i % 6)} style={{ width: (100 * p.bytes) / r.total + "%" }} />
                ) : null,
              )}
            </div>
            <div class="card sto-parts">{parts.map(part)}</div>
          </>
        )}
      </div>
      <div id="set-worktrees">
        <SectionHeader
          as="h3"
          title="Worktrees"
          meta={wt ? bytes(repos.reduce((n, x) => n + x.worktrees.reduce((m, w) => m + w.bytes, 0), 0)) : undefined}
        />
        {wErr && <Notice variant="danger">Could not list the worktrees: {wErr}</Notice>}
        {!wt && !wErr && <Loading page={false} label="Listing the worktrees" />}
        {wt && (
          <div class="card">
            <div class="kv">
              <Checkbox
                checked={wt.auto}
                onChange={() => auto(!wt.auto)}
                label={
                  <>
                    <span>Delete a worktree on its own once its PR merges</span>{" "}
                    <span class="t3">only when it is clean and no session works in it</span>
                  </>
                }
              />
            </div>
            {repos.map((x) => repo(x, !!cur && (cur === x.repo || cur.startsWith(x.repo + "/"))))}
            {!repos.length && (
              <p class="hint">No git projects yet: worktrees of the projects smithy knows show here.</p>
            )}
          </div>
        )}
      </div>
    </>
  );
}
