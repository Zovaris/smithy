// Fails when the live socket client (src/lib/socket.ts), bundled and minified alone, is over 1.5 KB gzip.
import { fileURLToPath } from "node:url";
import { build } from "rolldown";
import { gzipSync } from "node:zlib";

const LIMIT = 1.5 * 1024;
const entry = fileURLToPath(new URL("../src/lib/socket.ts", import.meta.url));
const out = await build({ input: entry, write: false, output: { format: "esm", minify: true } });
const n = gzipSync(out.output[0].code, { level: 9 }).length;
console.log(
  `${(n / 1024).toFixed(2).padStart(7)} KB  live socket client (limit ${(LIMIT / 1024).toFixed(2)} KB gzip, ${n} bytes)`,
);
if (n > LIMIT) {
  console.error("live socket client over its size limit");
  process.exit(1);
}
