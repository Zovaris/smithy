// What smithy knows of you: the settings you.* and people (docs/settings.md, "You"). Every conversation is
// told with your next message, so nothing here waits for a restart or a new session.
import { setSetting, unsetSetting } from "./actions";
import { APP } from "./channels";
import type { SettingRow } from "./parity";

export const FIELDS = ["name", "language", "talk", "words", "work"] as const;
export type Field = (typeof FIELDS)[number];
export type You = Record<Field, string>;
export type Talk = { v: string; t: string; says: string };

/** TALKS are the ways of talking, each with the same answer as it would sound. */
export const TALKS: Talk[] = [
  { v: "short", t: "Short and direct", says: "Fixed. It was the date. Merge it?" },
  { v: "warm", t: "Warm", says: "Good news, it works now. It was only the date. Shall I merge it for you?" },
  {
    v: "why",
    t: "Explains the why",
    says: "Fixed. The test mixed two time zones, so it broke every evening. Now both use UTC. Merge it?",
  },
  {
    v: "challenge",
    t: "Challenges me",
    says: "It passes, but we still save local time and it will come back. I would fix that first. Agree?",
  },
];
export const OWN_WAY: Talk = {
  v: "",
  t: "Smithy's own way",
  says: "Fixed: the test had the wrong date. Shall I merge it?",
};

const val = (rows: SettingRow[], key: string) => rows.find((r) => r.key === key)?.value ?? "";
export const youOf = (rows: SettingRow[]): You =>
  Object.fromEntries(FIELDS.map((f) => [f, val(rows, "you." + f)])) as You;

/** saveYou saves the fields given; an empty one is forgotten. */
export async function saveYou(set: Partial<You>): Promise<void> {
  for (const [f, v] of Object.entries(set))
    await (v.trim() ? setSetting("you." + f, v.trim()) : unsetSetting("you." + f));
}
/** asked keeps the welcome from ever showing again, here or on another device. */
export const asked = () => setSetting("you.asked", "true");

const CODES = "en es pt fr de it nl pl ru uk tr ar hi id vi ja ko zh".split(" ");
/** languages are the usual ones as [what is saved, how its speakers write it], those of this device first. */
export function languages(mine: readonly string[] = navigator.languages ?? []): [string, string][] {
  const own = mine.map((l) => l.split("-")[0].toLowerCase());
  const all = [...new Set([...own, ...CODES])];
  return all.flatMap((c): [string, string][] => {
    try {
      const saved = new Intl.DisplayNames(["en"], { type: "language" }).of(c);
      const said = new Intl.DisplayNames([c], { type: "language" }).of(c);
      return saved && said && saved !== c ? [[saved, said.replace(/^./, (x) => x.toLocaleUpperCase(c))]] : [];
    } catch {
      return [];
    }
  });
}

export type Known = { id: string; app: string; name: string; says: string };
const split = (id: string) => ({
  app: APP[id.split(":")[0]] ?? id.split(":")[0],
  user: id.split(":").slice(1).join(":"),
});

const parse = (rows: SettingRow[]): Record<string, Partial<You> & { asked?: boolean }> => {
  try {
    return JSON.parse(val(rows, "people") || "{}");
  } catch {
    return {};
  }
};

/** peopleOf are the others smithy knows something of, from your chat channels. */
export const peopleOf = (rows: SettingRow[]): Known[] =>
  Object.entries(parse(rows))
    .filter(([, p]) => FIELDS.some((f) => p[f]))
    .map(([id, p]) => ({
      id,
      app: split(id).app,
      name: p.name || split(id).user,
      says: [TALKS.find((t) => t.v === p.talk)?.t, p.language, p.words, p.work].filter(Boolean).join(" · "),
    }));

/** without is the setting people once id's profile is deleted; that they were asked stays, so nobody asks again. */
export const without = (rows: SettingRow[], id: string) => JSON.stringify({ ...parse(rows), [id]: { asked: true } });

const accounts = (rows: SettingRow[]) => val(rows, "you.accounts").split(",").filter(Boolean);
/** accountsOf are the chat accounts smithy takes for you. */
export const accountsOf = (rows: SettingRow[]) => accounts(rows).map((id) => ({ id, ...split(id) }));
/** notMe takes an account away from you: from then on it is a person of its own. */
export async function notMe(rows: SettingRow[], id: string): Promise<void> {
  await setSetting("people", JSON.stringify({ ...parse(rows), [id]: {} }));
  const rest = accounts(rows).filter((x) => x !== id);
  await (rest.length ? setSetting("you.accounts", rest.join(",")) : unsetSetting("you.accounts"));
}
