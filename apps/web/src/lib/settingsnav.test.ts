import { describe, expect, it } from "vitest";
import {
  appearanceParts,
  partsOf,
  configGroups,
  controlFor,
  groupOf,
  plainHelp,
  testLine,
  matchesRow,
  openSection,
  sectionOf,
  sections,
  titleOf,
  saveNote,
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
  it("leaves out rows a panel above already edits", () => {
    const g = configGroups([
      row("ui.theme", { group: "Appearance" }),
      row("ui.splash", { group: "Appearance" }),
      row("auto.paused", { group: "Serve" }),
    ]);
    expect(g.flatMap((x) => x.rows.map((r) => r.key))).toEqual(["ui.splash"]);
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
  it("leaves roles and providers to the Roster section", () => {
    const g = configGroups([
      row("roles.main", { group: "Models" }),
      row("provider.x.url", { group: "Models" }),
      row("tasks.location", { group: "Workflow" }),
      row("ui.splash", { group: "Appearance" }),
    ]);
    expect(g.map((x) => [x.id, x.rows.map((r) => r.key)])).toEqual([
      ["appearance", ["ui.splash"]],
      ["workflow", ["tasks.location"]],
    ]);
  });
  it("lists the sections under their headings, the daemon's groups in its order", () => {
    const nav = sections(
      configGroups([
        row("warden.max", { group: "Workflow" }),
        row("guard.enabled", { group: "Advanced" }),
        row("x.y", { group: "Labs" }),
      ]),
    );
    expect(nav.map((s) => s.id)).toEqual([
      "servers",
      "agents",
      "kit",
      "harnesses",
      "keys",
      "models",
      "appearance",
      "workflow",
      "serve",
      "notify",
      "devices",
      "advanced",
      "labs",
      "storage",
      "doctor",
    ]);
    expect(sections(configGroups([row("agent.effort", { group: "Agent" })])).find((s) => s.id === "agent")?.label).toBe(
      "Sessions",
    );
    expect(nav.find((s) => s.id === "models")?.label).toBe("Roster");
    expect([...new Set(nav.map((s) => s.group))]).toEqual([
      "This device",
      "Agents and models",
      "Interface",
      "Automation",
      "Connections",
      "System",
    ]);
  });
});

describe("appearance parts", () => {
  it("puts each key under its label, in the label's order, and a new key under More", () => {
    const parts = appearanceParts([
      row("ui.reduce_motion"),
      row("ui.new_thing"),
      row("ui.agent_tabs"),
      row("ui.splash"),
    ]);
    expect(parts.map((p) => [p.label, p.rows.map((r) => r.key)])).toEqual([
      ["Window", ["ui.agent_tabs"]],
      ["Motion", ["ui.reduce_motion", "ui.splash"]],
      ["More", ["ui.new_thing"]],
    ]);
  });
  it("leaves a part empty when the daemon sent none of its keys", () => {
    expect(appearanceParts([]).every((p) => !p.rows.length)).toBe(true);
  });
});

describe("page parts", () => {
  const row = (key: string): SettingRow => ({ key, value: "", src: "default", default: "", meaning: "", kind: "text" });
  it("splits Workflow into labelled parts, the rare keys behind Show advanced", () => {
    const parts = partsOf(
      "workflow",
      ["tasks.location", "git.branch", "warden.max", "ci.none", "linear.key_env", "linear.team", "x.new"].map(row),
    )!;
    expect(parts.map((p) => [p.label, p.rows.map((r) => r.key), p.more.map((r) => r.key)])).toEqual([
      ["Task lists", ["tasks.location"], []],
      ["Branches & worktrees", [], ["git.branch"]],
      ["Batches", ["warden.max"], []],
      ["Checks", [], ["ci.none"]],
      ["Linear", ["linear.team"], ["linear.key_env"]],
      ["More", ["x.new"], []],
    ]);
  });
  it("shows the opt-in statuses next to the label, as an editable list", () => {
    const parts = partsOf("serve", ["auto.mode", "auto.label", "auto.statuses"].map(row))!;
    expect(parts.find((p) => p.label === "Sources")?.rows.map((r) => r.key)).toEqual([
      "auto.mode",
      "auto.label",
      "auto.statuses",
    ]);
    expect(controlFor({ ...row("auto.statuses"), kind: "list" })).toBe("list");
    expect(plainHelp("auto.statuses")).toContain("without the label");
  });
  it("shows the spec step's settings right after the opt-in statuses, both editable", () => {
    const keys = ["auto.statuses", "auto.spec_statuses", "auto.spec_review_status", "auto.every"];
    const parts = partsOf("serve", keys.map(row))!;
    expect(parts.find((p) => p.label === "Sources")?.rows.map((r) => r.key)).toEqual(keys);
    expect(controlFor({ ...row("auto.spec_statuses"), kind: "list" })).toBe("list");
    expect(plainHelp("auto.spec_statuses")).toContain("instead of building it");
    expect(plainHelp("auto.spec_review_status")).toContain("once its spec is written");
  });
  it("hides the tailnet node's settings while it is off", () => {
    const r = (key: string, value = "", src = "default"): SettingRow => ({ ...row(key), value, src });
    const keys = (rs: SettingRow[]) => partsOf("advanced", rs)!.flatMap((p) => p.rows.map((x) => x.key));
    expect(keys([r("remote.tailnet", "off"), r("remote.tailnet_name")])).toEqual(["remote.tailnet"]);
    expect(keys([r("remote.tailnet", "on", "user"), r("remote.tailnet_name")])).toEqual([
      "remote.tailnet",
      "remote.tailnet_name",
    ]);
  });
  it("leaves a page without parts as one list", () => {
    expect(partsOf("tend", [row("tend.label")])).toBeUndefined();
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
  it("leaves other keys alone", () => {
    expect(plainHelp("tend.label")).toBeUndefined();
  });
});

describe("test result line", () => {
  it("rewrites the no-connector error and keeps the rest", () => {
    expect(
      testLine("no chat connector is set up (connect.<telegram|slack|discord>.notify or .chat, and its token)"),
    ).toBe("No channel is set up yet: add a Telegram, Slack or Discord channel below.");
    expect(testLine("telegram: sent")).toBe("telegram: sent");
  });
});

describe("last settings section", () => {
  const nav = [
    { id: "agents", label: "Agents" },
    { id: "appearance", label: "Appearance" },
    { id: "tend", label: "Tend" },
  ];
  const mem = (v?: string) => {
    const m = new Map<string, string>(v ? [["smithy.settings.section", v]] : []);
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, x: string) => void m.set(k, x), m };
  };
  it("opens a bare #/settings on the last section", () => {
    expect(openSection("#/settings", nav, mem("appearance"))).toBe("appearance");
    expect(openSection("#/settings", nav, mem())).toBe("agents");
  });
  it("opens on Agents with nothing remembered even when Servers is listed first", () => {
    expect(openSection("#/settings", [{ id: "servers", label: "Servers" }, ...nav], mem())).toBe("agents");
  });
  it("lets a named section win and remembers it", () => {
    const s = mem("appearance");
    expect(openSection("#/settings/tend", nav, s)).toBe("tend");
    expect(s.m.get("smithy.settings.section")).toBe("tend");
  });
  it("keeps a last section not listed yet", () => {
    const s = mem("workflow");
    expect(openSection("#/settings", nav, s)).toBe("agents");
    expect(s.m.get("smithy.settings.section")).toBe("workflow");
  });
});

describe("saveNote", () => {
  it("says the Roster keeps changes only on Save roster", () => {
    expect(saveNote("models", "", 3)).toBe("Changes keep when you save the roster");
  });
  it("says other sections save as you change them", () => {
    expect(saveNote("appearance", "", 0)).toBe("Saved as you change it");
    expect(saveNote("sessions", "", 2)).toBe("Saved as you change it");
    expect(saveNote("models", "theme", 0)).toBe("Saved as you change it");
    expect(saveNote("about", "", 0)).toBe("");
  });
});
