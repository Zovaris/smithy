// Settings > Storage: what smithy keeps on disk (GET /v1/storage), the clean actions, and each
// project's worktrees (GET /v1/storage/worktrees). Every delete goes through the daemon, which
// checks the target again; the screen only asks first.
import { getJSON, postJSON, send } from "./client";
import type {
  StorageFreed,
  StoragePart,
  StorageReport,
  StorageRepo,
  StorageWorktree,
  StorageWorktrees,
} from "./api.gen";

export type { StorageFreed, StoragePart, StorageReport, StorageRepo, StorageWorktree, StorageWorktrees };

export const loadStorage = (days: number) => getJSON<StorageReport>("/v1/storage?days=" + days);
export const loadWorktrees = () => getJSON<StorageWorktrees>("/v1/storage/worktrees");
export const clean = (action: string, days?: number) =>
  postJSON<StorageFreed>("/v1/storage/clean", days === undefined ? { action } : { action, days });
export const removeWorktree = (repo: string, path: string, force = false) =>
  postJSON<StorageFreed>("/v1/storage/worktrees/remove", { repo, path, force });
export const removeMerged = (repo: string) =>
  postJSON<StorageFreed>("/v1/storage/worktrees/remove", { repo, merged: true });
export const setAutoRemove = (on: boolean) =>
  send("PUT", "/v1/settings/git.worktree_auto_remove", { value: on ? "true" : "false" });

// missing is a bare 404 (the client's "HTTP 404", no daemon message): the route is not on this server,
// an older smithy than this app.
export const missing = (e: unknown): boolean => (e as Error | null)?.message === "HTTP 404";

// bytes renders a size the way apps/cli/internal/x/text.Bytes does: "512B", "1.5KB", "2.0MB", "3.1GB".
export function bytes(b: number): string {
  if (b >= 1 << 30) return (b / (1 << 30)).toFixed(1) + "GB";
  if (b >= 1 << 20) return (b / (1 << 20)).toFixed(1) + "MB";
  if (b >= 1 << 10) return (b / (1 << 10)).toFixed(1) + "KB";
  return b + "B";
}

// freed is the one line a delete reports.
export function freed(f: StorageFreed, what: string): string {
  const kept = f.kept?.length ? " · kept " + f.kept.join(", ") : "";
  return (f.removed || f.freed ? `Freed ${bytes(f.freed)}: ${what}` : `Nothing to free: ${what}`) + kept;
}

// cleanVerb is the button a part's clean action shows.
export const CLEAN: Record<string, string> = {
  sessions: "Delete old",
  vacuum: "Vacuum",
  logs: "Clear",
  caches: "Clear",
};

// cleanAsk is the one question a clean asks before it runs.
export function cleanAsk(p: StoragePart, prunable: number, days: number): string {
  switch (p.clean) {
    case "sessions":
      return prunable ? `Delete ${prunable} archived session${prunable === 1 ? "" : "s"} older than ${days} days?` : "";
    case "vacuum":
      return "Compact smithy.db now?";
    case "logs":
      return `Empty ${p.count ?? 0} log file${p.count === 1 ? "" : "s"} (${bytes(p.bytes)})?`;
    case "caches":
      return `Clear the caches (${bytes(p.bytes)})?`;
  }
  return "";
}

// mergedOf are a repo's merged worktrees that delete-all-merged removes (clean, unlocked, idle).
export const mergedOf = (r: StorageRepo) =>
  r.worktrees.filter((w) => w.merged && !w.dirty && !w.locked && !w.busy && !w.here);

// blocked says why a worktree cannot be removed at all, "" when it can.
export const blocked = (w: StorageWorktree) =>
  w.here ? "smithy runs here" : w.busy ? "a session works here" : w.locked ? "locked" : "";

// sortRepos puts the current project's repo first, then the largest.
export function sortRepos(rs: StorageRepo[], current: string): StorageRepo[] {
  const at = (r: StorageRepo) => (current && (current === r.repo || current.startsWith(r.repo + "/")) ? 0 : 1);
  const size = (r: StorageRepo) => r.worktrees.reduce((n, w) => n + w.bytes, 0);
  return [...rs].sort((a, b) => at(a) - at(b) || size(b) - size(a) || a.name.localeCompare(b.name));
}

// olderServer is the calm line for a server that has no /v1/storage: its smithy is older than this app.
export const olderServer = (version: string) =>
  `This server's smithy${version && version !== "dev" ? ` (${version.replace(/^(?=\d)/, "v")})` : ""} is older than this app and doesn't report storage. Update it to see this page.`;
