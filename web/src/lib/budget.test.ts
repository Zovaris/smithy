import { describe, expect, it } from "vitest";
import { budgetText } from "./budget";

describe("budget", () => {
  it("says today's spend, the cap when set and when it is reached", () => {
    expect(budgetText({ today: 0.333 })).toEqual({ text: "$0.33 today", over: false });
    expect(budgetText({ today: 85.91, cap: 120 })).toEqual({ text: "$85.91 today · cap $120.00", over: false });
    expect(budgetText({ today: 121, cap: 120 })).toEqual({ text: "$121.00 today · cap $120.00 · reached", over: true });
  });
});
