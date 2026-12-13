import { describe, expect, it } from "vitest";
import { doctorRows } from "./doctor";

describe("doctorRows", () => {
  it("puts failures and warnings first and keeps each fix with its check", () => {
    const rows = doctorRows([
      "daemon running",
      "ok git found",
      "warn no cheap model",
      "fix: smithy config set-model cheap x",
      "fail gh missing",
      "",
    ]);
    expect(rows).toEqual([
      { level: "fail", text: "gh missing" },
      { level: "warn", text: "no cheap model", fix: "smithy config set-model cheap x" },
      { level: "info", text: "daemon running" },
      { level: "ok", text: "git found" },
    ]);
  });
});
