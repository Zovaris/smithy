// @ts-expect-error the page has no Node types
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  closed,
  controlFor,
  groupOf,
  plainHelp,
  testLine,
  matchesRow,
  openSection,
  partsOf,
  placeOf,
  search,
  SECTIONS,
  sectionOf,
  stepNum,
  titleOf,
  unitOf,
} from "./settingsnav";
import type { SettingRow } from "./parity";

describe("settings labels and filter", () => {
  const row = (key: string, more: Partial<SettingRow> = {}): SettingRow => ({
    key,
    value: "",
    src: "default",
    default: "",
    meaning: "",
    kind: "text",
    ...more,
  });
  it("gives no second row to what a panel edits", () => {
    expect(placeOf(row("ui.theme", { group: "Appearance" }))).toBeNull();
    expect(placeOf(row("auto.paused", { group: "Serve" }))).toBeNull();
    expect(placeOf(row("roles.main", { group: "Models" }))).toBeNull();
    expect(placeOf(row("provider.x.url", { group: "Models" }))).toBeNull();
    expect(placeOf(row("ui.sounds_volume", { group: "Appearance" }))).toBeNull();
    expect(placeOf(row("kit.skills_off", { group: "Agent" }))).toBeNull();
  });
  it("does not show what smithy keeps for itself", () => {
    expect(placeOf(row("tend.offered", { group: "Tend" }))).toBeNull();
  });
  it("matches the label, the key or the meaning, ignoring case", () => {
    const r = row("agent.effort", { label: "Effort", meaning: "how hard the agent thinks" });
    expect(matchesRow(r, "EFFORT")).toBe(true);
    expect(matchesRow(r, "agent.eff")).toBe(true);
    expect(matchesRow(r, "thinks")).toBe(true);
    expect(matchesRow(r, "telegram")).toBe(false);
    expect(matchesRow(r, "  ")).toBe(true);
  });
  it("titles a row by its label, else its key", () => {
    expect(titleOf(row("agent.effort", { label: "Effort" }))).toBe("Effort");
    expect(titleOf(row("x.y"))).toBe("x.y");
  });
  it("takes the unit out of the label, to stand beside the number", () => {
    const r = row("ask.timeout", { label: "Wait for your answer (min)" });
    expect([titleOf(r), unitOf(r)]).toEqual(["Wait for your answer", "min"]);
    const s = row("btw.model", { label: "Model for side questions (/btw)" });
    expect([titleOf(s), unitOf(s)]).toEqual(["Model for side questions (/btw)", ""]);
  });
});

const row = (key: string, more: Partial<SettingRow> = {}): SettingRow => ({
  key,
  value: "",
  src: "default",
  default: "",
  meaning: "",
  kind: "text",
  ...more,
});

describe("settings sections", () => {
  it("reads the section from #/settings/<id> and #/setup/<id>", () => {
    expect(sectionOf("/settings/servers")).toBe("servers");
    expect(sectionOf("#/setup/roles")).toBe("roles");
    expect(sectionOf("/settings")).toBe("");
    expect(sectionOf("/setup?x=1")).toBe("");
  });
  it("groups a key by the daemon's group, Advanced without one", () => {
    expect(groupOf(row("warden.max", { group: "Workflow" }))).toBe("Workflow");
    expect(groupOf(row("zzz.new"))).toBe("Advanced");
  });
  it("puts a key a newer daemon adds under More in its group's section", () => {
    expect(placeOf(row("warden.new", { group: "Workflow" }))).toEqual({ sec: "workflow", part: "More", more: false });
    expect(placeOf(row("x.y", { group: "Labs" }))?.sec).toBe("advanced");
  });
  it("sends older addresses to the page that has their settings now", () => {
    for (const [from, to] of [
      ["harnesses", "kit"],
      ["agent", "sessions"],
      ["notify", "channels"],
      ["prompt", "sessions"],
      ["guard", "safety"],
    ]) {
      expect(sectionOf("#/settings/" + from)).toBe(to);
      expect(SECTIONS.some((x) => x.id === to)).toBe(true);
    }
  });
});

describe("page parts", () => {
  const row = (key: string): SettingRow => ({ key, value: "", src: "default", default: "", meaning: "", kind: "text" });
  it("splits Workflow into boxes, the rare keys behind Show advanced", () => {
    const parts = partsOf(
      "workflow",
      ["tasks.location", "git.branch", "warden.max", "ci.none", "linear.key_env", "linear.team"].map(row),
    );
    expect(parts.map((p) => [p.label, p.rows.map((r) => r.key), p.more.map((r) => r.key)])).toEqual([
      ["Task lists", ["tasks.location"], []],
      ["Batches", ["warden.max"], []],
      ["Linear", ["linear.team", "linear.key_env"], []],
      ["Git", [], ["git.branch", "ci.none"]],
    ]);
  });
  it("keeps the spec step's settings together, in one line until they are used", () => {
    const keys = ["auto.spec_statuses", "auto.spec_review_status"];
    const spec = (rs: SettingRow[]) => partsOf("serve", rs).find((p) => p.label === "A spec first")!;
    expect(spec(keys.map(row)).rows.map((r) => r.key)).toEqual(keys);
    expect(closed(spec(keys.map(row)))).toBe(true);
    expect(closed(spec([{ ...row(keys[0]), value: "Accepted", src: "user" }]))).toBe(false);
    expect(controlFor({ ...row("auto.statuses"), kind: "list" })).toBe("list");
    expect(plainHelp("auto.statuses")).toContain("without the label");
    expect(plainHelp("auto.spec_statuses")).toContain("instead of building it");
    expect(plainHelp("auto.spec_review_status")).toContain("once its spec is written");
  });
  it("shows the old channel settings only to who has one", () => {
    const [p] = partsOf("channels", [row("connect.slack.channel")]);
    expect([p.old, closed(p)]).toEqual([true, true]);
    expect(closed(partsOf("channels", [{ ...row("connect.slack.channel"), value: "C1", src: "user" }])[0])).toBe(false);
  });
  it("hides what does nothing until another setting has a value", () => {
    const keys = (mode: string) =>
      partsOf("advanced", [
        { ...row("daemon.mode"), default: "linger", value: mode },
        { ...row("daemon.linger"), value: "5m" },
      ]).flatMap((p) => p.rows.map((x) => x.key));
    expect(keys("linger")).toEqual(["daemon.mode", "daemon.linger"]);
    expect(keys("")).toEqual(["daemon.mode", "daemon.linger"]);
    expect(keys("persistent")).toEqual(["daemon.mode"]);
  });
  it("hides the tailnet node's settings while it is off", () => {
    const r = (key: string, value = "", src = "default"): SettingRow => ({ ...row(key), value, src });
    const keys = (rs: SettingRow[]) => partsOf("devices", rs).flatMap((p) => p.rows.map((x) => x.key));
    expect(keys([r("remote.tailnet", "off"), r("remote.tailnet_name")])).toEqual(["remote.tailnet"]);
    expect(keys([r("remote.tailnet", "on", "user"), r("remote.tailnet_name")])).toEqual([
      "remote.tailnet",
      "remote.tailnet_name",
    ]);
  });
});

describe("settings search", () => {
  const r = {
    key: "guard.block",
    label: "Also block",
    value: "",
    src: "default",
    default: "",
    meaning: "",
    kind: "text",
  };
  it("finds panels and keys, and says when a key is an advanced one", () => {
    expect(search("forge", []).map((x) => x.sec)).toEqual(["appearance"]);
    expect(search("also block", [r])).toEqual([
      expect.objectContaining({ sec: "safety", id: "s-guard-block", more: true }),
    ]);
    expect(search("  ", [r])).toEqual([]);
  });
  it("opens the box a found key waits in", () => {
    const team = { ...r, key: "linear.team", label: "Linear teams" };
    expect(search("linear teams", [team])).toEqual([expect.objectContaining({ sec: "workflow", more: true })]);
    expect(search("linear teams", [{ ...team, value: "ENG", src: "user" }])[0].more).toBe(false);
  });
  it("finds the sounds where they are set, once", () => {
    const sounds = { ...r, key: "ui.sounds", label: "Sounds", group: "Appearance" };
    expect(search("sounds", [sounds])).toEqual([expect.objectContaining({ sec: "notifications", id: "set-sounds" })]);
  });
});

describe("controlFor", () => {
  it("never leaves a fixed value as free text", () => {
    expect(controlFor(row("kit.mcp", { kind: "bool" }))).toBe("toggle");
    expect(controlFor(row("remote.tailnet", { kind: "enum", options: ["on", "off"] }))).toBe("toggle");
    expect(controlFor(row("daemon.mode", { kind: "enum", options: ["attached", "linger", "persistent"] }))).toBe(
      "select",
    );
    expect(controlFor(row("session.agent"))).toBe("agent");
    expect(controlFor(row("auto.agent"))).toBe("agent");
    expect(controlFor(row("session.model"))).toBe("model");
    expect(controlFor(row("notify.kinds", { kind: "list" }))).toBe("multi");
    expect(controlFor(row("tend.watch", { kind: "list" }))).toBe("multi");
    expect(controlFor(row("sessions.auto_archive"))).toBe("free");
    expect(controlFor(row("git.branch"))).toBe("text");
  });
});

describe("plain help", () => {
  it("says it in plain words, without commas lists, defaults or other keys", () => {
    for (const k of [
      "notify.kinds",
      "notify.style",
      "notify.telegram.chat",
      "connect.telegram.notify",
      "connect.telegram.chat",
      "connect.telegram.kinds",
      "connect.telegram.users",
      "connect.slack.notify",
      "connect.slack.chat",
      "connect.slack.channel",
      "connect.slack.kinds",
      "connect.slack.users",
      "connect.discord.notify",
      "connect.discord.chat",
      "connect.discord.channel",
      "connect.discord.kinds",
      "connect.discord.users",
      "connect.push.kinds",
    ]) {
      const t = plainHelp(k)!;
      expect(t, k).toBeTruthy();
      expect(t, k).not.toMatch(/comma|default|\bnotify\.|\bconnect\.|supergroup/i);
    }
  });
  it("leaves a key it does not know to the daemon's text", () => {
    expect(plainHelp("warden.new")).toBeUndefined();
  });
  it("covers every setting smithy has: a place of its own and one plain sentence", () => {
    const go: string = readFileSync("../cli/internal/data/config/config.go", "utf8");
    const keys = [...go.matchAll(/^\t\{"([\w.]+)", "/gm)].map((m) => m[1]);
    expect(keys.length).toBeGreaterThan(130);
    for (const k of keys) {
      const at = placeOf(row(k));
      // A repo's own commands are not the user's to set here (config.RepoOnly).
      if (!at || k.startsWith("stack.")) continue;
      expect(at.part, k + " has no box").not.toBe("More");
      expect(plainHelp(k), k + " has no plain help").toBeTruthy();
    }
  });
});

describe("test result line", () => {
  it("rewrites the no-connector error and keeps the rest", () => {
    expect(
      testLine("no chat connector is set up (connect.<telegram|slack|discord>.notify or .chat, and its token)"),
    ).toBe("No channel is set up yet: add one first.");
    expect(testLine("telegram: sent")).toBe("telegram: sent");
  });
});

describe("last settings section", () => {
  const mem = (v?: string) => {
    const m = new Map<string, string>(v ? [["smithy.settings.section", v]] : []);
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, x: string) => void m.set(k, x), m };
  };
  it("opens a bare #/setup on the last section, Agents at first", () => {
    expect(openSection("#/setup", mem("appearance"))).toBe("appearance");
    expect(openSection("#/settings", mem())).toBe("agents");
  });
  it("lets a named section win and remembers it", () => {
    const s = mem("appearance");
    expect(openSection("#/setup/tend", s)).toBe("tend");
    expect(s.m.get("smithy.settings.section")).toBe("tend");
  });
});

describe("one press of + or -", () => {
  it("stays inside the limits", () => {
    expect(stepNum(20, -1, 20, 100)).toBe(20);
    expect(stepNum(90, 1, 20, 100)).toBe(100);
    expect(stepNum(100, 1, 20, 100)).toBe(100);
    expect(stepNum(5, 1)).toBe(6);
    expect(stepNum(0, -1)).toBe(0);
  });
  it("jumps between no limit and the lowest one", () => {
    expect(stepNum(50, -1, 50, 200, true)).toBe(0);
    expect(stepNum(0, 1, 50, 200, true)).toBe(50);
    expect(stepNum(60, 1, 50, 200, true)).toBe(70);
  });
});
