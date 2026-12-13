import { describe, expect, it } from "vitest";
import popup from "../../../cli/internal/surface/tui/chat/chat_popup.go?raw";
import { ARGS, chip, SKILL } from "./args";
import { ACTIONS } from "./commands";

describe("command chip", () => {
  it("splits a known command from its argument and shows the hint while the argument is empty", () => {
    expect(chip("/btw")).toEqual({ cmd: "/btw", rest: "", ghost: " ask a side question…", need: true, skill: false });
    expect(chip("/btw ")).toEqual({ cmd: "/btw", rest: " ", ghost: "ask a side question…", need: true, skill: false });
    expect(chip("/btw why")).toEqual({ cmd: "/btw", rest: " why", ghost: "", need: true, skill: false });
    expect(chip("/model")?.need).toBe(false);
    expect(chip("/stop")).toEqual({ cmd: "/stop", rest: "", ghost: "", need: false, skill: false });
  });
  it("chips an installed skill with the generic hint, apart from the commands", () => {
    expect(chip("/use-smithy", ["use-smithy"])).toEqual({
      cmd: "/use-smithy",
      rest: "",
      ghost: " " + SKILL,
      need: false,
      skill: true,
    });
    expect(chip("/use-smithy go", ["use-smithy"])?.ghost).toBe("");
    expect(chip("/use-smithy")).toBeNull();
    expect(SKILL).toBe(/skillHint = "([^"]+)"/.exec(popup)?.[1]);
  });
  it("leaves anything that is not a smithy command alone", () => {
    expect(chip("/smelt fix")).toBeNull();
    expect(chip("/bt")).toBeNull();
    expect(chip("hello /btw")).toBeNull();
  });
  it("hints only commands the composer runs, and the same words as the TUI", () => {
    const names = ACTIONS.map((a) => a.name);
    expect(Object.keys(ARGS).filter((k) => !names.includes(k))).toEqual([]);
    const tui = Object.fromEntries([...popup.matchAll(/^\t"(\w+)": +"([^"]+)",$/gm)].map((m) => [m[1], m[2]]));
    expect(Object.keys(tui).length).toBeGreaterThan(5);
    for (const [k, v] of Object.entries(ARGS)) if (k in tui) expect([k, v]).toEqual([k, tui[k]]);
  });
});
