import { describe, expect, it } from "vitest";
import { latest, type TaskList } from "./tasks";

const l = (dir: string, updated: string, ...st: string[]): TaskList => ({
  dir,
  project: "/p",
  name: dir,
  updated,
  tasks: st.map((status, i) => ({ file: dir + i, nn: String(i), title: "", status, blockers: [] })),
});

describe("latest", () => {
  it("opens the newest list with open work", () => {
    expect(
      latest([
        l("a", "2026-01-01T00:00:00Z", "doing"),
        l("b", "2026-03-01T00:00:00Z", "done"),
        l("c", "2026-02-01T00:00:00Z", "todo"),
      ]),
    ).toBe("c");
  });
  it("falls back to the newest list", () => {
    expect(latest([l("a", "2026-01-01T00:00:00Z", "done"), l("b", "2026-03-01T00:00:00Z")])).toBe("b");
  });
  it("is empty with no lists", () => expect(latest([])).toBe(""));
});
