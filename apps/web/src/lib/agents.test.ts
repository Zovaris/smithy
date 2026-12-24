import { describe, expect, it } from "vitest";
import { binary, skillsLine, split } from "./agents";
import type { Ready } from "./setup";

const r = (name: string, ready: boolean, detail: string, kind: Ready["kind"] = "cli"): Ready => ({
  name,
  ready,
  detail,
  kind,
});

describe("agents", () => {
  it("names the command of a CLI, found or not", () => {
    expect(binary(r("claude", true, "/usr/local/bin/claude"))).toBe("claude");
    expect(binary(r("cursor", false, "cursor-agent not found"))).toBe("cursor-agent");
  });
  it("counts skills", () => {
    const h = {
      harness: "claude",
      present: true,
      skills_dir: "",
      smithy: ["a"],
      missing: ["b"],
      other: ["c"],
      mcp: [],
    };
    expect(skillsLine(h)).toBe("1 of 2 from smithy, 1 of your own");
  });
  it("splits ready, missing and API", () => {
    const s = split([r("claude", true, ""), r("grok", false, ""), r("api:openai", false, "", "api")]);
    expect([s.ready, s.missing, s.api].map((l) => l.map((a) => a.name))).toEqual([
      ["claude"],
      ["grok"],
      ["api:openai"],
    ]);
  });
});
