import { describe, expect, it } from "vitest";
import { ageShort, firstPage, nextPage, pageURL, PAGE_SIZE, prevPage, runsOf, type Filter } from "./sesslist";
import type { Sess } from "./store";

const none: Filter = { q: "", status: "", agent: "", project: "" };

describe("sessions list", () => {
  it("keeps background runs in a list of their own, under the same filters", () => {
    const run = (id: string, o: Partial<Sess> = {}) =>
      ({ id, title: "Check it", agent: "claude", dir: "/w/api", status: "done", ...o }) as Sess;
    const l = [
      run("s-1"),
      run("h-1"),
      run("h-2", { status: "failed", agent: "codex" }),
      run("h-3", { archived: true }),
    ];
    const ids = (f: Partial<Filter>) => runsOf(l, { ...none, ...f }).map((s) => s.id);
    expect(ids({})).toEqual(["h-1", "h-2"]);
    expect(ids({ status: "failed" })).toEqual(["h-2"]);
    expect(ids({ status: "archived" })).toEqual(["h-3"]);
    expect(ids({ agent: "claude" })).toEqual(["h-1"]);
    expect(ids({ project: "/w/web" })).toEqual([]);
    expect(ids({ q: "check" })).toEqual(["h-1", "h-2"]);
  });
  it("writes an age in a few characters", () => {
    const at = (s: number) => new Date(1e12 - s * 1000).toISOString();
    expect(ageShort(at(10), 1e12)).toBe("now");
    expect(ageShort(at(6 * 60), 1e12)).toBe("6m");
    expect(ageShort(at(2 * 3600), 1e12)).toBe("2h");
    expect(ageShort(at(3 * 86400), 1e12)).toBe("3d");
    expect(ageShort("", 1e12)).toBe("");
  });
  it("asks the daemon for one page with only the filters set", () => {
    expect(pageURL(none)).toBe(`/v1/sessions?limit=${PAGE_SIZE}&background=0`);
    expect(pageURL({ q: " fix ci ", status: "archived", agent: "codex", project: "/w/api" }, "123_s-1")).toBe(
      `/v1/sessions?limit=${PAGE_SIZE}&background=0&cursor=123_s-1&status=archived&agent=codex&project=%2Fw%2Fapi&q=fix+ci`,
    );
  });
  it("goes forward by the daemon's cursor and back by the ones it kept", () => {
    let p = nextPage(nextPage(firstPage(), "c1"), "c2");
    expect(p).toEqual({ cursors: ["", "c1", "c2"], at: 2 });
    p = prevPage(prevPage(p));
    expect(p.cursors[p.at]).toBe("");
    expect(prevPage(p).at).toBe(0);
    expect(nextPage(p, "x")).toEqual({ cursors: ["", "x"], at: 1 });
  });
});
