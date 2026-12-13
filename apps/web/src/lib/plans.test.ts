import { describe, expect, it } from "vitest";
import { ago, fieldOf, fileHref, fileParts, planHref, plansAt, prLabel, statusOf } from "./plans";

describe("plan file header", () => {
  const f = {
    name: "02-tui.md",
    text: "# 02 · TUI\nStatus: doing\nPR: https://github.com/o/r/pull/7\n\nBody",
    title: "02 · TUI",
    fields: [
      ["Status", "doing"],
      ["PR", "https://github.com/o/r/pull/7"],
      ["Spec", "./spec.md"],
    ] as [string, string][],
    body: "Body",
  };
  it("shows the header lines as fields and the body as markdown", () => {
    expect(fileParts(f)).toEqual({ title: "02 · TUI", fields: f.fields, md: "Body" });
  });
  it("keeps a file without header lines whole", () => {
    expect(fileParts({ ...f, fields: [], body: "x" })).toEqual({ title: "", fields: [], md: f.text });
  });
  it("links a field only when its value is a web link", () => {
    expect(fieldOf("PR", "https://github.com/o/r/pull/7")).toEqual({
      label: "#7",
      href: "https://github.com/o/r/pull/7",
      tone: "",
    });
    expect(fieldOf("Spec", "./spec.md")).toEqual({ label: "./spec.md", href: "", tone: "" });
    expect(fieldOf("PR", "javascript:alert(1)")).toEqual({ label: "javascript:alert(1)", href: "", tone: "" });
    expect(fieldOf("Status", "done")).toEqual({ label: "done", href: "", tone: "ok" });
  });
});

describe("plans addresses", () => {
  it("reads the plan and file a location names", () => {
    expect(plansAt("#/plans")).toEqual({});
    expect(plansAt("/plans/smithy/v029")).toEqual({ repo: "smithy", plan: "v029" });
    expect(plansAt("#/plans/smithy/v029/02-tui.md")).toEqual({ repo: "smithy", plan: "v029", file: "02-tui.md" });
    expect(plansAt("#/plans/a%20b/c%2Fd")).toEqual({ repo: "a b", plan: "c/d" });
    expect(plansAt("#/plans/only")).toEqual({});
  });
  it("builds the links back", () => {
    expect(planHref("a b", "v1")).toBe("#/plans/a%20b/v1");
    expect(fileHref("smithy", "v029", "spec.md")).toBe("#/plans/smithy/v029/spec.md");
    expect(plansAt(fileHref("s/x", "p?q", "01-a.md"))).toEqual({ repo: "s/x", plan: "p?q", file: "01-a.md" });
  });
});

describe("plan tasks", () => {
  it("shows a pull request link as its number", () => {
    expect(prLabel("https://github.com/o/r/pull/414")).toBe("#414");
    expect(prLabel("#12")).toBe("#12");
    expect(prLabel(undefined)).toBe("");
  });
  it("names a todo task waiting on a blocker blocked", () => {
    expect(statusOf({ status: "todo", blocked: true })).toEqual({ label: "blocked", tone: "err" });
    expect(statusOf({ status: "done" })).toEqual({ label: "done", tone: "ok" });
    expect(statusOf({ status: "doing" })).toEqual({ label: "doing", tone: "warn" });
    expect(statusOf({ status: "todo" })).toEqual({ label: "todo", tone: "" });
  });
  it("says how long ago a plan changed", () => {
    const now = Date.parse("2026-12-03T12:00:00Z");
    expect(ago("2026-12-03T11:59:40Z", now)).toBe("just now");
    expect(ago("2026-12-03T10:00:00Z", now)).toBe("2h ago");
    expect(ago("2026-11-28T12:00:00Z", now)).toBe("5d ago");
    expect(ago("0001-01-01T00:00:00Z", now)).toBe("-");
  });
});
