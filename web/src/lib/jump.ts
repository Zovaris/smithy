import type { Changes } from "./store";

// The session tools (the file explorer and the PR viewer) open through one window event, so any
// view can jump into them without the shell holding their code: /files and /pr, a PR line to its
// file, a `path:line` in the chat, a plan task's PR (prSession finds the session working on it).
// back is the tool closing this one returns to.
export type Tool = { kind: "files"; id: string; path?: string; line?: number; back?: Tool } | { kind: "pr"; id: string; back?: Tool };

export const TOOL_EVENT = "smithy:tool";

export const openTool = (t: Tool) => void dispatchEvent(new CustomEvent(TOOL_EVENT, { detail: t }));
export const openFiles = (id: string, path?: string, line?: number, back?: Tool) => openTool({ kind: "files", id, path, line, back });
export const openPR = (id: string) => openTool({ kind: "pr", id });

const MENTION = /(?:^|[\s(["'`])((?:[\w.-]+\/)*[\w-][\w.-]*\.[A-Za-z]\w*):(\d+)/;

// mention is the first path:line in s (a path with a file extension, then a line number).
export function mention(s: string): { path: string; line: number } | null {
  const m = MENTION.exec(s);
  return m && +m[2] > 0 ? { path: m[1].replace(/^\.\//, ""), line: +m[2] } : null;
}

// prSession is the session whose branch has the PR at url, from the sessions' changes.
export function prSession(changes: Record<string, Changes> | undefined, url: string): string | undefined {
  return Object.entries(changes ?? {}).find(([, c]) => c.pr?.url === url)?.[0];
}
