import type { PRDiffPage, PRFileDiff, PRList, PRThread, PRView } from "./api.gen";
import { getJSON } from "./client";
import { split } from "./files";

// The PR viewer's data: the session's branch against its base (GET /pr), its files' diffs a page
// at a time (GET /pr/diff), and rows: every file's diff in one scroll with review threads under
// the line they are on. Read-only: nothing here writes.

export const PAGE = 20;

const base = (id: string) => "/v1/sessions/" + encodeURIComponent(id) + "/pr";

// prQuery is GET /pr's query: number asks for that PR of the repo instead of the folder's branch.
export const prQuery = (commit: string, refresh: boolean, number: number) => {
  const q = new URLSearchParams({ commit, refresh: refresh ? "1" : "" });
  if (number > 0) q.set("number", String(number));
  return q.toString();
};
export const loadPR = (id: string, commit = "", refresh = false, number = 0) =>
  getJSON<PRView>(base(id) + "?" + prQuery(commit, refresh, number));
// loadPRs is the picker's list: the repo's open PRs, then its recently merged ones.
export const loadPRs = (id: string) => getJSON<PRList>("/v1/sessions/" + encodeURIComponent(id) + "/prs");
// needsPick: the folder's branch has no PR and GitHub answered, so /pr opens on the picker.
export const needsPick = (v: PRView, number: number) => number === 0 && !v.pr && !v.github && !v.notice;
export const loadPage = (id: string, v: PRView, commit: string, page: number) =>
  getJSON<PRDiffPage>(
    base(id) +
      "/diff?" +
      new URLSearchParams({ base: v.base_sha, head: v.head, commit, offset: String(page * PAGE), limit: String(PAGE) }),
  );

export type Row =
  | { k: "file"; f: number }
  | { k: "hunk" | "meta" | "note"; text: string }
  | { k: "line"; text: string; old: number; new: number; f: number }
  | { k: "pair"; a: string; b: string; old: number; new: number; f: number }
  | { k: "thread"; t: PRThread };

const HUNK = /^@@ -(\d+)(?:,\d+)? \+(\d+)/;

// body is a file's diff without the header lines its file row stands for.
// Under the first @@ every line is of the file, whatever it starts with.
export function body(d: string): string[] {
  const l = d.replace(/\n$/, "").split("\n");
  const at = l.findIndex((x) => x.startsWith("@@"));
  const head = at < 0 ? l : l.slice(0, at);
  return [
    ...head.filter((x) => !/^(diff --git |index |--- |\+\+\+ |new file mode |deleted file mode )/.test(x)),
    ...l.slice(head.length),
  ];
}

// rows lays out every file: its header, its diff (unified, or split side by side) and each review
// thread under its line (LEFT threads on the old line, RIGHT on the new); threads off the diff
// close the file. A file whose diff is not loaded yet is one note row.
export function rows(v: PRView, diffs: Record<number, PRFileDiff>, splitOn: boolean): Row[] {
  const out: Row[] = [];
  const threads = v.pr?.threads ?? [];
  v.files.forEach((file, f) => {
    out.push({ k: "file", f });
    const mine = threads.filter((t) => t.path === file.path);
    const placed = new Set<PRThread>();
    const put = (side: string, n: number) => {
      for (const t of mine)
        if (!placed.has(t) && t.side === side && t.line === n) {
          placed.add(t);
          out.push({ k: "thread", t });
        }
    };
    const d = diffs[f];
    if (!d) out.push({ k: "note", text: "Reading…" });
    else if (d.notice) out.push({ k: "note", text: d.notice });
    else if (!body(d.diff).some((l) => l.trim())) out.push({ k: "note", text: "No line changes." });
    else {
      let o = 0,
        n = 0;
      const hunk = (l: string) => {
        const m = HUNK.exec(l);
        if (m) {
          o = +m[1];
          n = +m[2];
        }
        out.push({ k: "hunk", text: l });
      };
      if (splitOn) {
        for (const [a, b] of split(body(d.diff))) {
          if (a.startsWith("@@")) hunk(a);
          else if (a === b && a.startsWith(" ")) {
            out.push({ k: "pair", a, b, old: o, new: n, f });
            put("LEFT", o++);
            put("RIGHT", n++);
          } else if (a === b) out.push({ k: "meta", text: a });
          else {
            const lo = a.startsWith("-") ? o++ : 0,
              ln = b.startsWith("+") ? n++ : 0;
            out.push({ k: "pair", a, b, old: lo, new: ln, f });
            if (lo) put("LEFT", lo);
            if (ln) put("RIGHT", ln);
          }
        }
      } else {
        for (const l of body(d.diff)) {
          if (l.startsWith("@@")) hunk(l);
          else if (l.startsWith("+")) {
            out.push({ k: "line", text: l, old: 0, new: n, f });
            put("RIGHT", n++);
          } else if (l.startsWith("-")) {
            out.push({ k: "line", text: l, old: o, new: 0, f });
            put("LEFT", o++);
          } else if (l.startsWith(" ") || l === "") {
            out.push({ k: "line", text: l, old: o, new: n, f });
            put("LEFT", o++);
            put("RIGHT", n++);
          } else out.push({ k: "meta", text: l });
        }
      }
    }
    for (const t of mine) if (!placed.has(t)) out.push({ k: "thread", t });
  });
  return out;
}

// text is what search matches in a row.
export function text(r: Row, v: PRView): string {
  switch (r.k) {
    case "file":
      return v.files[r.f].path;
    case "pair":
      return r.a + "\n" + r.b;
    case "thread":
      return r.t.comments.map((c) => c.author + " " + c.body).join("\n");
    default:
      return r.text;
  }
}

// fileAt is the file the row at i belongs to: the last file row at or above it.
export function fileAt(rs: Row[], i: number): number {
  for (; i >= 0; i--) {
    const r = rs[i];
    if (r?.k === "file") return r.f;
  }
  return -1;
}

// next is the index of the next row (step 1) or previous one (-1) from i that is, else i.
export function next(rs: Row[], i: number, step: 1 | -1, is: (r: Row) => boolean): number {
  for (let j = i + step; j >= 0 && j < rs.length; j += step) if (is(rs[j])) return j;
  return i;
}

// pages are the diff pages the files of rows [from, to) need that are not loaded or asked.
export function pages(rs: Row[], from: number, to: number, have: Set<number>): number[] {
  const out = new Set<number>();
  for (let i = Math.max(from, 0); i < Math.min(to, rs.length); i++) {
    const r = rs[i];
    if (r.k === "file" && !have.has(Math.floor(r.f / PAGE))) out.add(Math.floor(r.f / PAGE));
  }
  return [...out];
}
