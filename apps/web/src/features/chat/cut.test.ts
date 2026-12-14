import { describe, expect, it, vi } from "vitest";
import { cut } from "./cut";

vi.mock("../../lib/notify", () => ({ notify: vi.fn() }));

describe("cut", () => {
  it("cuts the session and opens the new one", async () => {
    const opened: string[] = [];
    const s = await cut(
      "s-1",
      async (id) => ({ id: "s-c", cut_from: id }) as never,
      (id) => opened.push(id),
    );
    expect(opened).toEqual(["s-c"]);
    expect(s?.cut_from).toBe("s-1");
  });

  it("stays put and says why when the daemon refuses", async () => {
    const { notify } = await import("../../lib/notify");
    const opened: string[] = [];
    expect(
      await cut(
        "s-1",
        async () => Promise.reject(new Error("not enough conversation to compact yet")),
        (id) => opened.push(id),
      ),
    ).toBeUndefined();
    expect(opened).toEqual([]);
    expect(notify).toHaveBeenCalledWith("Could not cut: not enough conversation to compact yet");
  });
});
