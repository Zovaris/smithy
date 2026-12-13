import { describe, expect, it } from "vitest";
import { closeWarning } from "./closing";

describe("closeWarning", () => {
  it("warns only on an attached daemon with work running", () => {
    expect(closeWarning("attached", 2)).toBe(
      "closing this tab will not stop 2 running sessions; the daemon exits after they finish",
    );
    expect(closeWarning("attached", 1)).toBe(
      "closing this tab will not stop 1 running session; the daemon exits after it finishes",
    );
    expect(closeWarning("attached", 0)).toBe("");
    expect(closeWarning("linger", 3)).toBe("");
    expect(closeWarning("persistent", 3)).toBe("");
    expect(closeWarning(undefined, 3)).toBe("");
  });
});
