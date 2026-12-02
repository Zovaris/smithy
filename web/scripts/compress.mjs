// Writes name.br (brotli, max quality) and name.gz (gzip level 9) next to each compressible file of
// the build, so the daemon serves the bytes as they are (internal/web picks one by Accept-Encoding).
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { brotliCompressSync, constants, gzipSync } from "node:zlib";

const COMPRESSIBLE = /\.(?:js|css|html|svg|json|webmanifest)$/;
const MIN_BYTES = 1024;

export function compress(dir) {
  for (const e of readdirSync(dir, { withFileTypes: true, recursive: true })) {
    if (!e.isFile() || !COMPRESSIBLE.test(e.name)) continue;
    const file = join(e.parentPath, e.name);
    const raw = readFileSync(file);
    if (raw.length < MIN_BYTES) continue;
    const br = brotliCompressSync(raw, {
      params: {
        [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY,
        [constants.BROTLI_PARAM_SIZE_HINT]: raw.length,
      },
    });
    if (br.length < raw.length) writeFileSync(`${file}.br`, br);
    const gz = gzipSync(raw, { level: 9 });
    if (gz.length < raw.length) writeFileSync(`${file}.gz`, gz);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  compress(fileURLToPath(new URL("../../internal/web/dist/app/", import.meta.url)));
}
