import { describe, expect, it } from "vitest";
import { ready } from "./ready";

describe("ready", () => {
  it("runs a use made before the value once it is set, and stops it", () => {
    const r = ready<string>();
    const got: string[] = [];
    let stopped = 0;
    const stop = r.use((x) => (got.push("a:" + x), () => stopped++));
    const never = r.use((x) => (got.push("b:" + x), () => {}));
    never();
    expect(got).toEqual([]);
    r.set("sock");
    expect(got).toEqual(["a:sock"]);
    stop();
    expect(stopped).toBe(1);
    r.use((x) => (got.push("c:" + x), () => {}));
    expect(got).toEqual(["a:sock", "c:sock"]);
  });
});
