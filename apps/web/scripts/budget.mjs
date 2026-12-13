// Fails when the gzipped JS+CSS loaded on first visit (index.html's scripts, preloads and styles)
// is above the budget; brotli and raw bytes are reported too (raw is what a wrapper loading from disk reads). Lazy screen chunks are not counted: they load when their route opens.
import { readFileSync } from "node:fs";
import { brotliCompressSync, constants, gzipSync } from "node:zlib";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

// The daemon's build by default (36 KB); `node scripts/budget.mjs dist-app` checks the app build (40 KB,
// ADR 0010 amendment). Lazy-loading stays the rule for both.
const BUDGET = (process.argv[2] === "dist-app" ? 40 : 36) * 1024;
const dist = fileURLToPath(
  process.argv[2]
    ? new URL("../" + process.argv[2] + "/", import.meta.url)
    : new URL("../../cli/internal/surface/web/dist/app/", import.meta.url),
);
const html = readFileSync(join(dist, "index.html"), "utf8");
const refs = [...html.matchAll(/(?:src|href)="(?:\.\/|\/)?(assets\/[^"]+\.(?:js|css))"/g)].map((m) => m[1]);
const kb = (n) => `${(n / 1024).toFixed(2).padStart(7)} KB`;
let total = 0;
let brTotal = 0;
let rawTotal = 0;
console.log("   gzip      brotli          raw");
for (const r of new Set(refs)) {
  const raw = readFileSync(join(dist, r));
  const n = gzipSync(raw, { level: 9 }).length;
  const b = brotliCompressSync(raw, {
    params: { [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY },
  }).length;
  total += n;
  brTotal += b;
  rawTotal += raw.length;
  console.log(`${kb(n)}  ${kb(b)}  ${kb(raw.length)}  ${r}`);
}
console.log(
  `${kb(total)}  ${kb(brTotal)}  ${kb(rawTotal)}  first load (budget ${(BUDGET / 1024).toFixed(2)} KB gzip, ${total} of ${BUDGET} bytes)`,
);
if (total > BUDGET) {
  console.error("over budget");
  process.exit(1);
}
