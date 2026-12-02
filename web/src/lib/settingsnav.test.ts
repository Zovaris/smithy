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
  it("groups a key by the daemon's group, else by its prefix", () => {
    expect(groupOf(row("warden.max"))).toBe("Warden");
    expect(groupOf(row("connect.slack.chat"))).toBe("Notifications");
    expect(groupOf(row("btw.model"))).toBe("Sessions");
    expect(groupOf(row("zzz.new"))).toBe("Other");
    expect(groupOf(row("warden.max", { group: "Batches" }))).toBe("Batches");
  });
  it("leaves roles and providers to the Model roles section", () => {
    const g = configGroups([row("roles.main"), row("provider.x.url"), row("ui.splash"), row("tasks.location")]);
    expect(g.map((x) => [x.id, x.rows.map((r) => r.key)])).toEqual([["appearance", ["ui.splash"]], ["tasks", ["tasks.location"]]]);
  });
  it("lists the fixed sections around the config groups, Servers last", () => {
    const ids = sections(configGroups([row("warden.max"), row("guard.enabled"), row("ui.theme")])).map((s) => s.id);
    expect(ids[0]).toBe("agents");
    expect(ids).toContain("warden");
    expect(ids.filter((x) => x === "guard" || x === "appearance")).toEqual(["appearance", "guard"]);
    expect(ids[ids.length - 1]).toBe("servers");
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
