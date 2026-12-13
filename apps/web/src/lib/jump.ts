import type { Changes, Item } from "./store";

// The session tools (the file explorer and the PR viewer) open through one window event, so any
// view can jump into them without the shell holding their code: /files and /pr, a PR line to its
// file, a `path:line` in the chat, a plan task's PR (prSession finds the session working on it).
// back is the tool closing this one returns to; a /pr to return to keeps where it was (at).
export type PRAt = { cur: number; top: number; commit: string; split: boolean };
// /commits opens a commit as a pr tool with sha: the PR viewer showing that one commit.
export type LogAt = { ref: string; path: string; text: string; sel: number };
export type Tool =
  | { kind: "files"; id: string; path?: string; line?: number; back?: Tool }
  | { kind: "pr"; id: string; back?: Tool; at?: PRAt; sha?: string }
  | { kind: "commits"; id: string; back?: Tool; at?: LogAt };

export const TOOL_EVENT = "smithy:tool";

export const openTool = (t: Tool) => void dispatchEvent(new CustomEvent(TOOL_EVENT, { detail: t }));
export const openFiles = (id: string, path?: string, line?: number, back?: Tool) =>
  openTool({ kind: "files", id, path, line, back });
export const openPR = (id: string) => openTool({ kind: "pr", id });
export const openCommits = (id: string) => openTool({ kind: "commits", id });

const MENTION = /(?:^|[\s(["'`])((?:[\w.-]+\/)*[\w-][\w.-]*\.[A-Za-z]\w*):(\d+)/;

// mention is the first path:line in s (a path with a file extension, then a line number).
export function mention(s: string): { path: string; line: number } | null {
  const m = MENTION.exec(s);
  return m && +m[2] > 0 ? { path: m[1].replace(/^\.\//, ""), line: +m[2] } : null;
}

// mentions are every path:line in s with where each starts and ends, for linking plain text.
export function mentions(s: string): { path: string; line: number; at: number; end: number }[] {
  const out: { path: string; line: number; at: number; end: number }[] = [];
  const re = new RegExp(MENTION.source, "g");
  for (let m: RegExpExecArray | null; (m = re.exec(s));) {
    if (+m[2] <= 0) continue;
    const at = m.index + m[0].indexOf(m[1]);
    out.push({ path: m[1].replace(/^\.\//, ""), line: +m[2], at, end: m.index + m[0].length });
  }
  return out;
}

const ARG_PATHS = ["path", "file_path", "notebook_path", "file"];

// sessionPaths is every file the session's tools named (Read, Edit, Write and the like), so plain
// text links only a path the session really touched.
export function sessionPaths(items: Item[]): Set<string> {
  const out = new Set<string>();
  for (const it of items) {
    if (it.kind !== "agent") continue;
    for (const p of it.parts) {
      if (p.kind !== "tools") continue;
      for (const t of p.tools) {
        const a = t.args as Record<string, unknown> | undefined;
        for (const k of ARG_PATHS)
          if (a && typeof a[k] === "string" && a[k]) out.add((a[k] as string).replace(/^\.\//, ""));
      }
    }
  }
  return out;
}

// knownPath says whether path names one of paths: the same path, or one is the other's tail at a
// folder boundary (tools often log absolute paths, the chat a repo-relative one).
export function knownPath(paths: Set<string>, path: string): boolean {
  if (paths.has(path)) return true;
  for (const p of paths) if (p.endsWith("/" + path) || path.endsWith("/" + p)) return true;
  return false;
}

// prSession is the session whose branch has the PR at url, from the sessions' changes.
export function prSession(changes: Record<string, Changes> | undefined, url: string): string | undefined {
  return Object.entries(changes ?? {}).find(([, c]) => c.pr?.url === url)?.[0];
}
