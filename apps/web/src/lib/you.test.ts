import { beforeEach, describe, expect, it, vi } from "vitest";

const calls: string[][] = [];
vi.mock("./actions", () => ({
  setSetting: async (k: string, v: string) => void calls.push(["set", k, v]),
  unsetSetting: async (k: string) => void calls.push(["unset", k]),
}));
import { accountsOf, languages, notMe, peopleOf, saveYou, TALKS, without, youOf } from "./you";
import type { SettingRow } from "./parity";

const row = (key: string, value: string): SettingRow => ({
  key,
  value,
  src: "user",
  default: "",
  meaning: "",
  kind: "text",
});
const people = JSON.stringify({ "discord:1": { name: "Kim", talk: "warm" }, "slack:U2": { asked: true } });

describe("you", () => {
  beforeEach(() => void (calls.length = 0));
  it("reads the settings, empty when nothing is set", () => {
    expect(youOf([row("you.name", "Sam")])).toEqual({ name: "Sam", language: "", talk: "", words: "", work: "" });
  });
  it("saves what is given and forgets what is emptied", async () => {
    await saveYou({ name: " Sam ", words: " " });
    expect(calls).toEqual([
      ["set", "you.name", "Sam"],
      ["unset", "you.words"],
    ]);
  });
  it("lists the languages of this device first, under the names their speakers use", () => {
    const l = languages(["es-CO", "en-US"]);
    expect(l[0]).toEqual(["Spanish", "Español"]);
    expect(l[1]).toEqual(["English", "English"]);
    expect(new Set(l.map((x) => x[0])).size).toBe(l.length);
  });
  it("shows only the people something is known of, and forgets one but not that they were asked", () => {
    expect(peopleOf([row("people", people)])).toEqual([{ id: "discord:1", app: "Discord", name: "Kim", says: "Warm" }]);
    expect(JSON.parse(without([row("people", people)], "discord:1"))["discord:1"]).toEqual({ asked: true });
    expect(peopleOf([row("people", "not json")])).toEqual([]);
  });
  it("makes an account that is not yours a person of its own first", async () => {
    const rows = [row("you.accounts", "discord:9,slack:U1")];
    expect(accountsOf(rows).map((a) => a.app)).toEqual(["Discord", "Slack"]);
    await notMe(rows, "discord:9");
    expect(calls).toEqual([
      ["set", "people", '{"discord:9":{}}'],
      ["set", "you.accounts", "slack:U1"],
    ]);
  });
  it("gives each way of talking a sample", () => {
    expect(TALKS.map((t) => t.v)).toEqual(["short", "warm", "why", "challenge"]);
    expect(TALKS.every((t) => t.says)).toBe(true);
  });
});
