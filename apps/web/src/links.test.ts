import { describe, expect, it } from "vitest";
import { safeHref } from "./lib/href";

// Read as text: the web has no Node types.
const fs = "node:fs";
const { readFileSync, readdirSync, statSync } = (await import(fs)) as {
  readFileSync: (u: URL, e: "utf8") => string;
  readdirSync: (u: URL) => string[];
  statSync: (u: URL) => { isDirectory(): boolean };
};

function sources(dir: URL): [string, string][] {
  return readdirSync(dir).flatMap((n): [string, string][] => {
    const u = new URL(n, dir);
    if (statSync(u).isDirectory()) return sources(new URL(n + "/", dir));
    return n.endsWith(".tsx") && !n.includes(".test.") ? [[u.pathname, readFileSync(u, "utf8")]] : [];
  });
}

describe("external links", () => {
  it("lets only http, https and mailto through", () => {
    expect(safeHref("https://github.com/o/r/pull/1")).toBe("https://github.com/o/r/pull/1");
    expect(safeHref("javascript:alert(document.domain)")).toBe("");
    expect(safeHref(" JavaScript:alert(1)")).toBe("");
    expect(safeHref("data:text/html,<script>alert(1)</script>")).toBe("");
    expect(safeHref(undefined)).toBe("");
  });

  // A PR, check or issue URL comes from the daemon, or through the hub from a saved server: a
  // hostile one must not hand the page a javascript: link.
  it("sends every new-tab link and window.open through safeHref", () => {
    const bad: string[] = [];
    for (const [file, src] of sources(new URL("./", import.meta.url))) {
      for (const m of src.matchAll(/<a\b[^>]*target="_blank"[^>]*>/g)) {
        const href = /href=\{([^}]*)\}/.exec(m[0])?.[1] ?? "";
        const sanitized = href.startsWith("safeHref(") || (href === "href" && /const href = safeHref\(/.test(src));
        if (!sanitized) bad.push(`${file}: ${m[0].slice(0, 80)}`);
      }
      for (const m of src.matchAll(/\b(?:window\.)?open\([^)]*"_blank"/g)) bad.push(`${file}: ${m[0]}`);
    }
    expect(bad).toEqual([]);
  });
});
