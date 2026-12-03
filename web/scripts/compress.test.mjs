import { mkdtempSync, writeFileSync, readFileSync, existsSync, mkdirSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { brotliDecompressSync } from "node:zlib";
import { expect, test } from "vitest";
import { compress } from "./compress.mjs";

test("writes only .br next to compressible files over the threshold", () => {
  const dir = mkdtempSync(join(tmpdir(), "compress-"));
  mkdirSync(join(dir, "assets"));
  const big = "const x = 1;\n".repeat(200);
  writeFileSync(join(dir, "assets", "a.js"), big);
  writeFileSync(join(dir, "index.html"), "<p>tiny</p>");
  writeFileSync(join(dir, "icon.png"), Buffer.alloc(4096));
  compress(dir);
  expect(brotliDecompressSync(readFileSync(join(dir, "assets", "a.js.br"))).toString()).toBe(big);
  expect(existsSync(join(dir, "assets", "a.js.gz"))).toBe(false);
  expect(existsSync(join(dir, "index.html.br"))).toBe(false);
  expect(existsSync(join(dir, "icon.png.br"))).toBe(false);
  compress(dir);
  expect(existsSync(join(dir, "assets", "a.js.br.br"))).toBe(false);
});
