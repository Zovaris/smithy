import { describe, expect, it } from "vitest";
import { ageShort, runWord, firstPage, nextPage, pageURL, PAGE_SIZE, prevPage, type Filter } from "./sesslist";

const none: Filter = { q: "", status: "", agent: "", project: "" };

describe("sessions list", () => {
  it("names a background run by its state, never its event", () => {
    expect(runWord("waiting")).toBe("waiting on you");
    expect(runWord("failed")).toBe("failed");
    expect(runWord("working")).toBe("working");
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
    expect(pageURL(none)).toBe(`/v1/sessions?limit=${PAGE_SIZE}`);
    expect(pageURL({ q: " fix ci ", status: "archived", agent: "codex", project: "/w/api" }, "123_s-1")).toBe(
      `/v1/sessions?limit=${PAGE_SIZE}&cursor=123_s-1&status=archived&agent=codex&project=%2Fw%2Fapi&q=fix+ci`,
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
