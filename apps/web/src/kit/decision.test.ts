import { describe, expect, it } from "vitest";
import type { Dec } from "../lib/store";
import { answerIcon, kindIcon } from "./decision";

const of = (question: string, id = "ask:1") => kindIcon({ id, session: "", question, options: [], asked: "" } as Dec);

describe("the icon of a question", () => {
  it("comes from what it asks, not from what to know first", () => {
    expect(of("Create the bot deepseek?\nIt opens a pull request when asked.")).toBe("bot");
    expect(of("Merge the button?\nIt runs every day.")).toBe("merge");
    expect(of("Turn on prs?\nIt lists the pull requests.", "routine:prs/1")).toBe("clock");
  });
  it("tells no from not yet", () => {
    expect([answerIcon("No", false), answerIcon("Not yet", false), answerIcon("Hold", false)]).toEqual([
      "x",
      "clock",
      "clock",
    ]);
  });
});
