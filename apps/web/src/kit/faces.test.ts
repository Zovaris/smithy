import { describe, expect, it } from "vitest";
import { facesOf, faceText, KEYS, parse, pick } from "./faces";

const names = Array.from({ length: 30 }, (_, i) => "bot" + i);

describe("faces", () => {
  it("differ in shape and in colour while there are any left", () => {
    const l = Object.values(facesOf(names));
    expect(new Set(l.map((p) => p.color)).size).toBe(30);
    expect(new Set(l.map((p) => p.shape)).size).toBe(30);
    expect(facesOf([...names, "more"]).more).toBeTruthy();
  });
  it("keep the one a file names", () => {
    const own = parse("round-iris-crown-wink-smile-blush", "a");
    const l = facesOf(["a", "b"], { a: own });
    expect(l.a).toEqual(own);
    expect(l.b.color).not.toBe("iris");
  });
  it("read back as they are written, for any name", () => {
    for (const n of names) expect(parse(faceText(pick(n)), "other")).toEqual(pick(n));
    expect(Object.values(KEYS).flat().join("")).not.toContain("-");
  });
  it("take an old name for its expression and the rest from the bot's name", () => {
    expect(parse("wink", "a")).toEqual({ ...pick("a"), eyes: "wink", mouth: "smile" });
    expect(parse("round-nothing", "a")).toEqual({ ...pick("a"), shape: "round" });
  });
});
