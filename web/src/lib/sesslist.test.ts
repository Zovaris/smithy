import { describe, expect, it } from "vitest";
import { firstPage, nextPage, pageURL, PAGE_SIZE, prevPage, type Filter } from "./sesslist";

const none: Filter = { q: "", status: "", agent: "", project: "" };

describe("sessions list", () => {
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
