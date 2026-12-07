import { describe, expect, it } from "vitest";
import { swatch } from "./palettes";

const css = `/* x */
[a][data-accent="rose"] { --t-bg: #fff; --t-card: #eee; --t-text: #111; --t-text-3: #777; --t-ember: #c25; }
@media (prefers-color-scheme: dark) { [a]:not([data-mode="light"]) { --t-bg: #222; } }
[a][data-accent="rose"][data-mode="dark"] { --t-bg: #000; --t-text: #fafafa; --t-text-3: #999; --t-ember: #f69; }`;

describe("theme swatches", () => {
  it("reads the light rule first and the data-mode dark rule for dark", () => {
    expect(swatch(css, false)).toEqual({ bg: "#fff", card: "#eee", text: "#111", muted: "#777", accent: "#c25" });
    expect(swatch(css, true)).toEqual({ bg: "#000", card: "#000", text: "#fafafa", muted: "#999", accent: "#f69" });
  });
  it("has nothing for a sheet without colors", () => expect(swatch("a { color: red; }", false)).toBeNull());
});
