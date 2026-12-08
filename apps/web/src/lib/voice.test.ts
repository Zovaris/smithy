import { describe, expect, it } from "vitest";
import { keepVoice, voiceOf } from "./voice";

describe("read-aloud voice", () => {
  const list = [{ name: "Samantha" }, { name: "Daniel" }] as SpeechSynthesisVoice[];
  it("finds the chosen voice, else the system default", () => {
    keepVoice("Daniel");
    expect(voiceOf(list)?.name).toBe("Daniel");
    expect(voiceOf(list, "")).toBeNull();
    expect(voiceOf(list, "Gone")).toBeNull();
  });
});
