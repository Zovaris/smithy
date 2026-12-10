import { describe, expect, it } from "vitest";
import { origin, originLabel } from "./origin";

const sessions = { "s-1a2b3c4d5e6f": { id: "s-1a2b3c4d5e6f", title: "fix the login", dir: "/Users/me/acme/web" } };

describe("origin", () => {
  it("names the session an ask came from when it shows outside that session", () => {
    const o = origin({ session: "s-1a2b3c4d5e6f" }, sessions, "s-other");
    expect(o).toEqual({ id: "s-1a2b3c4d5e6f", title: "fix the login", project: "web", short: "1a2b3c4d" });
    expect(originLabel(o!)).toBe("fix the login · web · 1a2b3c4d");
  });
  it("says nothing in the ask's own session or for a warden question", () => {
    expect(origin({ session: "s-1a2b3c4d5e6f" }, sessions, "s-1a2b3c4d5e6f")).toBeNull();
    expect(origin({ session: "" }, sessions)).toBeNull();
  });
  it("still gives the short id of a session not loaded here", () => {
    expect(originLabel(origin({ session: "s-zz99yy88xx" }, sessions)!)).toBe("zz99yy88");
  });
});
