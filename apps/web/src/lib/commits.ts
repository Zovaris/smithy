import type { CommitDetail, CommitLog, CommitRefs } from "./api.gen";
import { getJSON } from "./client";

// /commits' data: the session repo's log a page at a time (GET /commits), what it can start from
// (GET /commits/refs) and one commit (GET /commit; its diff is /pr/diff, drawn by the PR viewer).
// Read-only: nothing here writes.

export const LOG_PAGE = 100;

const at = (id: string, sub: string, q: Record<string, string>) =>
  "/v1/sessions/" + encodeURIComponent(id) + "/" + sub + "?" + new URLSearchParams(q);

export type Query = { ref: string; path: string; text: string };

export const loadLog = (id: string, q: Query, skip: number) =>
  getJSON<CommitLog>(
    at(id, "commits", { ref: q.ref, path: q.path, q: q.text, skip: String(skip), limit: String(LOG_PAGE) }),
  );
export const loadRefs = (id: string) => getJSON<CommitRefs>(at(id, "commits/refs", {}));
export const loadCommit = (id: string, sha: string) => getJSON<CommitDetail>(at(id, "commit", { sha }));

// ago is how long before now an ISO date is, in one unit, the way the TUI says it.
export function ago(iso: string, now = Date.now()): string {
  const s = (now - Date.parse(iso)) / 1000;
  if (!(s >= 60)) return "just now";
  if (s < 3600) return Math.floor(s / 60) + "m ago";
  if (s < 48 * 3600) return Math.floor(s / 3600) + "h ago";
  return Math.floor(s / 86400) + "d ago";
}

// refKind tones a decoration: head, tag, remote or branch.
export function refKind(r: string): "head" | "tag" | "remote" | "branch" {
  if (r.startsWith("HEAD")) return "head";
  if (r.startsWith("tag: ")) return "tag";
  return r.includes("/") ? "remote" : "branch";
}

// refOptions is the ref picker's list: HEAD, then local branches, remotes and tags.
export const refOptions = (r: CommitRefs | null) =>
  r
    ? [
        { v: "", l: "HEAD" + (r.head ? " (" + r.head + ")" : "") },
        ...[...r.local, ...r.remote].map((b) => ({ v: b, l: b })),
        ...r.tags.map((t) => ({ v: t, l: "tag " + t })),
      ]
    : [{ v: "", l: "HEAD" }];
