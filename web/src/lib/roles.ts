// Model roles (ADR 0019): each role is a chain, the primary first and then the fallbacks smithy moves
// to on a usage limit, quota or auth error. Stored as roles.<role>, a comma list of entries.
import type { SettingRow } from "./parity";

export const ROLES = [
  { role: "main", label: "Main", meaning: "new sessions" },
  { role: "cheap", label: "Cheap", meaning: "cheap workers (smithy agent --role cheap)" },
  { role: "strong", label: "Strong", meaning: "strong workers (smithy agent --role strong)" },
  { role: "decisions", label: "Decisions", meaning: "smithy consult, the model that settles decisions" },
  { role: "btw", label: "/btw", meaning: "side questions; session is the session's own model" },
];

const entryRe = /^(session|api:[A-Za-z0-9._/@+-]{1,160}|acp:[a-z][a-z0-9_-]{0,63}|[a-z][a-z0-9_-]{0,63}(:[A-Za-z0-9._:/@+][A-Za-z0-9._:/@+-]{0,127})?)$/;

export const validEntry = (e: string) => entryRe.test(e) && !e.startsWith("session:");

export const chainOf = (v: string) => v.split(",").map((x) => x.trim()).filter(Boolean);

export const addEntry = (c: string[], e: string) => ((e = e.trim()), !validEntry(e) || c.includes(e) ? c : [...c, e]);

export function moveEntry(c: string[], i: number, d: -1 | 1): string[] {
  const j = i + d;
  if (j < 0 || j >= c.length) return c;
  const n = [...c];
  [n[i], n[j]] = [n[j], n[i]];
  return n;
}

export const primary = (c: string[], i: number) => [c[i], ...c.filter((_, k) => k !== i)];

export const removeEntry = (c: string[], i: number) => c.filter((_, k) => k !== i);

export type Provider = { name: string; url: string; protocol: string; models: string };

// providersOf lists the custom providers /v1/settings names (provider.<name>.url, with .protocol
// for an API provider and its manual .models); their key stays in the daemon's auth store.
export function providersOf(rows: SettingRow[]): Provider[] {
  const val = (k: string) => rows.find((r) => r.key === k)?.value ?? "";
  return rows.flatMap((r) => {
    const m = /^provider\.([a-z][a-z0-9_-]*)\.url$/.exec(r.key);
    if (!m) return [];
    const p = "provider." + m[1] + ".";
    return [{ name: m[1], url: r.value, protocol: val(p + "protocol"), models: val(p + "models") }];
  });
}

// entryOf is the chain entry for an agent picked from the list and a model picked for it: <cli>:<model>,
// the CLI alone for its default, api:<provider>/<model> (an API agent needs a model) or session.
export function entryOf(agent: string, kind: "cli" | "api", model: string): string {
  const m = model.trim();
  if (agent === "session") return "session";
  if (kind === "api") return m ? agent + "/" + m : "";
  return m ? agent + ":" + m : agent;
}
