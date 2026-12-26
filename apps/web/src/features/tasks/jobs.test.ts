import { describe, expect, it } from "vitest";
import type { Job } from "../../lib/api.gen";
import { ended, foldJobs, foldOutput, status } from "./jobs";

const job = (id: string, state: string, started: number, x: Partial<Job> = {}): Job => ({
  id,
  cmd: "make " + id,
  state,
  code: 0,
  started,
  took_ms: 0,
  ...x,
});

describe("background tasks", () => {
  it("takes the snapshot as the list, newest first", () => {
    const r = foldJobs([job("j9", "done", 9)], {
      topic: "jobs",
      method: "snapshot",
      data: [job("j1", "done", 1), job("j2", "running", 2)],
    });
    expect(r.list.map((j) => j.id)).toEqual(["j2", "j1"]);
    expect(r.ended).toBeUndefined();
  });
  it("replaces a job by id and reports the one that ended", () => {
    const l = [job("j2", "running", 2), job("j1", "done", 1)];
    const r = foldJobs(l, { topic: "jobs", data: job("j2", "failed", 2, { code: 3 }) });
    expect(r.list.map((j) => j.id + ":" + j.state)).toEqual(["j2:failed", "j1:done"]);
    expect(r.ended?.id).toBe("j2");
    expect(foldJobs(r.list, { topic: "jobs", data: job("j3", "running", 3) }).list[0].id).toBe("j3");
    expect(foldJobs(r.list, { topic: "jobs", data: job("j2", "failed", 2) }).ended).toBeUndefined();
  });
  it("appends output lines, a snapshot replaces them", () => {
    const l = foldOutput([{ text: "a" }], { topic: "job/j1", data: { lines: [{ text: "b", err: true }] } });
    expect(l).toEqual([{ text: "a" }, { text: "b", err: true }]);
    expect(foldOutput(l, { topic: "job/j1", method: "snapshot", data: { lines: [{ text: "z" }] } })).toEqual([
      { text: "z" },
    ]);
  });
  it("words a job's state", () => {
    expect(status(job("j1", "running", 1))).toBe("running");
    expect(status(job("j1", "failed", 1, { code: 2 }))).toBe("exit 2");
    expect(status(job("j1", "stopped", 1, { code: -1, error: "stopped" }))).toBe("stopped");
    expect(ended(job("j1", "done", 1, { took_ms: 9000 }))).toBe("Finished: make j1");
    expect(ended(job("j1", "failed", 1, { took_ms: 9000 }))).toBe("Failed: make j1");
    expect(ended(job("j1", "done", 1, { took_ms: 90 }))).toBe("");
    expect(ended(job("j1", "stopped", 1, { took_ms: 9000 }))).toBe("");
  });
});
