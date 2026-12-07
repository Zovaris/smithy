import { describe, expect, it } from "vitest";
import { configGroups, controlFor, groupOf, matchesRow, sectionOf, sections, titleOf } from "./settingsnav";
import type { SettingRow } from "./parity";

describe("settings labels and filter", () => {
  const row = (key: string, more: Partial<SettingRow> = {}): SettingRow => ({ key, value: "", src: "default", default: "", meaning: "", kind: "text", ...more });
  it("leaves out rows a panel above already edits", () => {
    const g = configGroups([row("ui.theme", { group: "Appearance" }), row("ui.splash", { group: "Appearance" }), row("auto.paused", { group: "Serve" })]);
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

const row = (key: string, more: Partial<SettingRow> = {}): SettingRow => ({ key, value: "", src: "default", default: "", meaning: "", kind: "text", ...more });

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
  it("leaves roles and providers to the Model roles section", () => {
    const g = configGroups([row("roles.main", { group: "Models" }), row("provider.x.url", { group: "Models" }), row("tasks.location", { group: "Workflow" }), row("ui.splash", { group: "Appearance" })]);
    expect(g.map((x) => [x.id, x.rows.map((r) => r.key)])).toEqual([["appearance", ["ui.splash"]], ["workflow", ["tasks.location"]]]);
  });
  it("lists the sections under their headings, the daemon's groups in its order", () => {
    const nav = sections(configGroups([row("warden.max", { group: "Workflow" }), row("guard.enabled", { group: "Advanced" }), row("x.y", { group: "Labs" })]));
    expect(nav.map((s) => s.id)).toEqual(["servers", "agents", "kit", "harnesses", "keys", "models", "appearance", "workflow", "serve", "notify", "devices", "advanced", "labs", "storage", "doctor"]);
    expect([...new Set(nav.map((s) => s.group))]).toEqual(["This device", "Agents & models", "Interface", "Automation", "Connections", "System"]);
  });
});

describe("controlFor", () => {
  it("never leaves a fixed value as free text", () => {
    expect(controlFor(row("kit.mcp", { kind: "bool" }))).toBe("toggle");
    expect(controlFor(row("session.agent"))).toBe("agent");
    expect(controlFor(row("auto.agent"))).toBe("agent");
    expect(controlFor(row("session.model"))).toBe("model");
    expect(controlFor(row("notify.kinds", { kind: "list" }))).toBe("multi");
    expect(controlFor(row("git.branch"))).toBe("text");
  });
});
