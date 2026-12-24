// The ask panel's data: an option split into label, description and the recommended mark, the
// step of a stepped ask, and the small highlighter the option preview uses for code and diffs.
import type { Dec } from "./store";

// step is the question a stepped ask shows at i: the decision with that question's fields.
export function step(d: Dec, i: number): Dec {
  const q = d.questions?.[i];
  if (!q || (d.questions?.length ?? 0) < 2) return d;
  return {
    ...d,
    question: q.question,
    options: q.options?.length ? q.options : ["yes", "no"],
    previews: q.previews,
    topic: q.topic,
    other: q.other === true,
    multi: false,
  };
}

// denyOnly leaves deny as the one option of a call with a stored key: the daemon takes no approval
// from a browser, which it cannot tell from an agent holding the same token.
export const denyOnly = (d: Dec): Dec => (d.id.startsWith("secret:") ? { ...d, options: ["deny"] } : d);

// joinAnswers is a stepped ask's one answer, as the daemon's api.JoinAnswers writes it.
export const joinAnswers = (qs: { question: string }[], as: string[]) =>
  qs.map((q, i) => `${q.question} → ${as[i]?.trim() || "skipped"}`).join("\n");

// isAsk is an agent's question (it takes a free answer); a warden decision, a guard or a
// permission is a decision, and so are a call with a stored key and what a bot asks to confirm.
export const isAsk = (d: { id: string }) => !confirms(d) && !/^(decide|guard|perm|secret):/.test(d.id);

// confirms is what a bot asks a person to change: the mode, the model, a merge or a routine. It takes a button only.
export const confirms = (d: { id: string }) => /^(mode|model|pr|routine):/.test(d.id);

// takesText is whether what you type in the composer can be the answer: not for a stored key, nor for
// what only a button may confirm.
export const takesText = (d: { id: string }) => !confirms(d) && !d.id.startsWith("secret:");

export type Opt = { label: string; desc: string; recommended: boolean };

const REC = /\s*\((recommended)\)\s*$/i;

export function option(o: string): Opt {
  const at = o.indexOf(" — ");
  let label = at < 0 ? o : o.slice(0, at);
  let desc = at < 0 ? "" : o.slice(at + 3);
  let recommended = false;
  if (REC.test(label) || REC.test(desc)) {
    recommended = true;
    label = label.replace(REC, "");
    desc = desc.replace(REC, "");
  }
  return { label: label.trim(), desc: desc.trim(), recommended };
}

export const hasPreview = (d: Dec) => !!d.previews?.some((p) => p.trim());

export type Tok = { t: string; k?: "kw" | "str" | "com" | "num" | "add" | "del" | "hunk" };

const KW =
  /^(func|return|if|else|for|range|const|let|var|function|import|export|from|type|interface|struct|package|class|def|async|await|new|nil|null|true|false|switch|case|default|break|continue)$/;
const TOKEN =
  /(\/\/.*$|#.*$)|("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|`[^`]*`)|(\b\d[\d_.]*\b)|([A-Za-z_]\w*)|([^A-Za-z_\d"'`/#]+|.)/g;

// highlight splits code into tokens; a diff (lang "diff" or every changed line +/-) marks whole lines.
export function highlight(code: string, lang = ""): Tok[][] {
  const lines = code.split("\n");
  const diff = lang === "diff" || lang === "patch";
  return lines.map((l) => {
    if (diff) {
      if (l.startsWith("@@")) return [{ t: l, k: "hunk" }];
      if (l.startsWith("+")) return [{ t: l, k: "add" }];
      if (l.startsWith("-")) return [{ t: l, k: "del" }];
      return [{ t: l }];
    }
    const out: Tok[] = [];
    for (const m of l.matchAll(TOKEN)) {
      const [all, com, str, num, word] = m;
      if (com) out.push({ t: all, k: "com" });
      else if (str) out.push({ t: all, k: "str" });
      else if (num) out.push({ t: all, k: "num" });
      else if (word && KW.test(word)) out.push({ t: all, k: "kw" });
      else if (out.length && !out[out.length - 1].k) out[out.length - 1].t += all;
      else out.push({ t: all });
    }
    return out;
  });
}

export type Piece =
  { t: "md"; text: string } | { t: "code"; lang: string; code: string } | { t: "img"; alt: string; src: string };

const IMG = /^!\[([^\]]*)\]\(([^)\s]+)\)\s*$/;

// pieces splits a preview into markdown, fenced code and standalone image lines.
export function pieces(src: string): Piece[] {
  const out: Piece[] = [];
  let md: string[] = [];
  const flush = () => (md.join("\n").trim() && out.push({ t: "md", text: md.join("\n") }), (md = []));
  const ls = src.replace(/\r/g, "").split("\n");
  for (let i = 0; i < ls.length; i++) {
    const l = ls[i];
    const img = IMG.exec(l.trim());
    if (l.startsWith("```")) {
      flush();
      const body: string[] = [];
      for (i++; i < ls.length && !ls[i].startsWith("```"); i++) body.push(ls[i]);
      out.push({ t: "code", lang: l.slice(3).trim().split(/\s/)[0], code: body.join("\n") });
    } else if (img) {
      flush();
      out.push({ t: "img", alt: img[1], src: img[2] });
    } else md.push(l);
  }
  flush();
  return out;
}
