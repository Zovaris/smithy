import { describe, expect, it } from "vitest";
import { configGroups, controlFor, groupOf, sectionOf, sections } from "./settingsnav";
import type { SettingRow } from "./parity";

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
  it("lists the daemon's groups in its order between the fixed sections", () => {
    const ids = sections(configGroups([row("warden.max", { group: "Workflow" }), row("guard.enabled", { group: "Advanced" })])).map((s) => s.id);
    expect(ids).toEqual(["agents", "kit", "harnesses", "keys", "appearance", "models", "workflow", "serve", "notify", "servers", "advanced", "doctor"]);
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
