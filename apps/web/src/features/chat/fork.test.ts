import { describe, expect, it, vi } from "vitest";
import { fork } from "./fork";

vi.mock("../../lib/notify", () => ({ notify: vi.fn() }));

describe("fork", () => {
  it("forks the session at the message and opens the new one", async () => {
    const calls: unknown[] = [];
    const opened: string[] = [];
    const s = await fork(
      "s-1",
      42,
      async (id, at) => (calls.push([id, at]), { id: "s-f", fork_of: id, fork_at: at } as never),
      (id) => opened.push(id),
    );
    expect(calls).toEqual([["s-1", 42]]);
    expect(opened).toEqual(["s-f"]);
    expect(s?.fork_of).toBe("s-1");
  });

  it("stays put and says why when the daemon refuses", async () => {
    const { notify } = await import("../../lib/notify");
    const opened: string[] = [];
    const s = await fork(
      "s-1",
      7,
      async () => Promise.reject(new Error("at: not a message of session s-1")),
      (id) => opened.push(id),
    );
    expect(s).toBeUndefined();
    expect(opened).toEqual([]);
    expect(notify).toHaveBeenCalledWith("Could not fork: at: not a message of session s-1");
  });
});
