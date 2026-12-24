// A bot's file as the page that writes it edits it: the keys of its header, one at a time, and what the
// bot is told. Comments and keys the page does not show stay where they are.
import { choice, type Ready } from "./setup";

const KEYS = ["about", "role", "model", "effort", "skills", "autonomy", "face"] as const;
export type BotKey = (typeof KEYS)[number];

const open = (text: string) => {
  const t = text.replace(/\r\n/g, "\n");
  const m = /^---\n((?:.*\n)*?)---(?:\n|$)/.exec(t);
  return m ? { head: m[1].split("\n").slice(0, -1), told: t.slice(m[0].length) } : { head: [], told: t };
};
const keyOf = (l: string) => (l.trim().startsWith("#") ? "" : l.split(":")[0].trim());
const close = (head: string[], told: string) => (head.length ? "---\n" + head.join("\n") + "\n---\n" + told : told);

/** headOf is a key of the header as it is written, "" when it is not there. */
export function headOf(text: string, k: BotKey): string {
  const l = open(text).head.find((x) => keyOf(x) === k);
  return l ? l.slice(l.indexOf(":") + 1).replace(/^ /, "") : "";
}
export const toldOf = (text: string) => open(text).told;

/** setHead writes a key where it is, or in its order when it is new; an empty one leaves the file. */
export function setHead(text: string, k: BotKey, v: string): string {
  const { head, told } = open(text);
  const line = `${k}: ${v.replace(/\n/g, " ")}`;
  const i = head.findIndex((l) => keyOf(l) === k);
  if (!v) {
    if (i >= 0) head.splice(i, 1);
  } else if (i >= 0) head[i] = line;
  else {
    const at = head.findIndex((l) => KEYS.indexOf(keyOf(l) as BotKey) > KEYS.indexOf(k));
    head.splice(at < 0 ? head.length : at, 0, line);
  }
  return close(head, told);
}
export const setTold = (text: string, told: string) => close(open(text).head, told);

export const skillsOf = (text: string) =>
  headOf(text, "skills")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);

/** runsOn is what a model line names: the agent and its model, as the model picker takes them. */
export function runsOn(model: string): { agent: string; model: string } {
  const m = model.trim();
  if (m.startsWith("api:")) {
    const [agent, ...rest] = m.split("/");
    return { agent, model: rest.join("/") };
  }
  if (m.startsWith("acp:")) return { agent: m, model: "" };
  const [agent, ...rest] = m.split(":");
  return { agent, model: rest.join(":") };
}
/** modelLine is the line for an agent and a model, "" while an agent by key has none yet. */
export function modelLine(r: Ready, model: string): string {
  const c = choice(r, model);
  return c ? [c.agent, c.model].filter(Boolean).join(":") : "";
}
