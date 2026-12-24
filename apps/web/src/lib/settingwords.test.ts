// @ts-expect-error the page has no Node types
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { vocabOf } from "./settingsnav";
import { freeOf, word } from "./settingwords";

describe("the words of a setting's values", () => {
  it("names every value of a list with a fixed set", () => {
    for (const k of [
      "notify.kinds",
      "connect.slack.kinds",
      "watch.events",
      "tend.watch",
      "auto.sources",
      "linear.states",
    ])
      for (const v of vocabOf(k)!) expect(word(k, v), `${k}: ${v}`).not.toBe(v);
  });
  it("names every value the daemon lets a setting take", () => {
    // Drawn as pictures or switches, or numbers.
    const own = ["ui.theme", "ui.transparency", "ui.home_art", "remote.tailnet", "session.auto_compact_percent"];
    const go = readFileSync("../cli/internal/data/config/edit.go", "utf8");
    const enums = [.../var enums = [^\n]*\n([\s\S]*?)\n}/.exec(go)![1].matchAll(/"([\w.]+)":\s*\{(.*)\},/g)];
    expect(enums.length).toBeGreaterThan(10);
    for (const [, k, vs] of enums)
      if (!own.includes(k)) for (const [, v] of vs.matchAll(/"([^"]*)"/g)) expect(word(k, v), `${k}: ${v}`).not.toBe(v);
  });
  it("leaves what you wrote yourself as it is", () => {
    expect(word("btw.model", "claude:haiku")).toBe("claude:haiku");
    expect(word("git.branch", "main")).toBe("main");
    expect(freeOf("btw.model")).toEqual(["session"]);
    expect(freeOf("git.branch")).toBeUndefined();
  });
});
