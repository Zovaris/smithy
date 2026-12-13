import type { FileSearch } from "./api.gen";
import { getJSON } from "./client";

// The read-only file explorer's data: one tree level per request, files as windows of lines with
// spans pre-highlighted by the daemon (smithy-md), changed-file marks and per-file diffs.
export type Entry = { name: string; dir?: boolean; link?: boolean; size?: number };
export type Span = [cls: string, text: string];
export type Win = {
  path: string;
  offset: number;
  total: number;
  size: number;
  lines: string[];
  spans?: Span[][];
  binary?: boolean;
  too_big?: boolean;
  notice?: string;
};
export type Row = { path: string; name: string; depth: number; dir: boolean };

export const CHUNK = 400;

const base = (id: string) => "/v1/sessions/" + encodeURIComponent(id);
const q = (o: Record<string, string | number>) =>
  new URLSearchParams(Object.entries(o).map(([k, v]) => [k, String(v)])).toString();

export const listDir = (id: string, path: string) =>
  getJSON<{ entries: Entry[] }>(base(id) + "/files?" + q({ path })).then((r) => r.entries);
export const readChunk = (id: string, path: string, chunk: number) =>
  getJSON<Win>(base(id) + "/file?" + q({ path, offset: chunk * CHUNK, limit: CHUNK, hl: 1 }));
export const marks = (id: string) =>
  getJSON<{ marks: Record<string, string> }>(base(id) + "/files/marks").then((r) => r.marks ?? {});
export const diff = (id: string, path: string) =>
  getJSON<{ diff: string; notice?: string }>(base(id) + "/files/diff?" + q({ path })).then((r) => r.notice || r.diff);
// search is the lines holding query across the folder (the daemon's bundled ripgrep), sensitive
// files left out.
export const search = (id: string, query: string) => getJSON<FileSearch>(base(id) + "/files/search?" + q({ q: query }));
export const find = (id: string, query: string) =>
  getJSON<{ paths: string[] }>(base(id) + "/files/find?" + q({ q: query })).then((r) => r.paths);

const join = (dir: string, name: string) => (dir ? dir + "/" + name : name);

// rows is the tree as shown: each open folder's loaded children under it.
export function rows(kids: Record<string, Entry[]>, open: Set<string>): Row[] {
  const out: Row[] = [];
  const walk = (dir: string, depth: number) => {
    for (const e of kids[dir] ?? []) {
      const p = join(dir, e.name);
      out.push({ path: p, name: e.name, depth, dir: !!e.dir });
      if (e.dir && open.has(p)) walk(p, depth + 1);
    }
  };
  walk("", 0);
  return out;
}

// mark is a file's change mark (M A D U R), or "•" for a folder holding a changed file.
export function mark(r: Row, m: Record<string, string>): string {
  if (!r.dir) return m[r.path] ?? "";
  const pre = r.path + "/";
  return Object.keys(m).some((p) => p.startsWith(pre)) ? "•" : "";
}

// missing is the chunks lines [from, to) need that are not loaded or loading.
export function missing(from: number, to: number, have: Set<number>): number[] {
  const out: number[] = [];
  for (let c = Math.floor(Math.max(0, from) / CHUNK); c * CHUNK < to; c++) if (!have.has(c)) out.push(c);
  return out;
}

// split pairs a unified diff's removed and added runs side by side: [old, new] per row, "" where
// a side has none; headers and context sit on both sides.
export function split(lines: string[]): [string, string][] {
  const out: [string, string][] = [];
  let del: string[] = [],
    add: string[] = [];
  const flush = () => {
    for (let i = 0; i < Math.max(del.length, add.length); i++) out.push([del[i] ?? "", add[i] ?? ""]);
    del = [];
    add = [];
  };
  for (const l of lines) {
    if (/^(\+\+\+|---)/.test(l)) {
      flush();
      out.push([l, l]);
    } else if (l.startsWith("-")) del.push(l);
    else if (l.startsWith("+")) add.push(l);
    else {
      flush();
      out.push([l, l]);
    }
  }
  flush();
  return out;
}

// diffClass colors a unified diff line.
export function diffClass(l: string): string {
  if (/^(\+\+\+|---|diff |index )/.test(l)) return "meta";
  if (l.startsWith("+")) return "add";
  if (l.startsWith("-")) return "del";
  if (l.startsWith("@@")) return "hunk";
  return "";
}

// isMd reports a file /files opens rendered: .md and .markdown.
export const isMd = (p: string) => /\.(md|markdown)$/i.test(p);
