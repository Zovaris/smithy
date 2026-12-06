// The desktop release assets (.github/workflows/apps.yml):
//   node scripts/release.mjs collect <platform> <out>   copy this runner's bundles as smithy-desktop-<platform>.<ext>
//   node scripts/release.mjs latest <dir> <version> <repo>   write <dir>/latest.json for the updater
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

// KINDS are the bundles worth shipping, by file ending; update marks the one the updater installs.
export const KINDS = [
  { end: ".app.tar.gz", ext: "app.tar.gz", update: true },
  { end: ".dmg", ext: "dmg" },
  { end: ".AppImage", ext: "AppImage", update: true },
  { end: ".deb", ext: "deb" },
  { end: "-setup.exe", ext: "setup.exe", update: true },
  { end: ".msi", ext: "msi" },
];

export const assetName = (platform, ext) => `smithy-desktop-${platform}.${ext}`;

// latest is the updater manifest from the shipped names and their signatures.
export function latest(files, sigs, version, repo, date) {
  const platforms = {};
  for (const f of files) {
    const k = KINDS.find((k) => k.update && f.endsWith("." + k.ext));
    const m = /^smithy-desktop-([a-z]+-[a-z0-9_]+)\./.exec(f);
    if (!k || !m || !sigs[f + ".sig"]) continue;
    platforms[m[1]] = { signature: sigs[f + ".sig"].trim(), url: `https://github.com/${repo}/releases/download/v${version}/${f}` };
  }
  return { version, notes: `smithy ${version}`, pub_date: date, platforms };
}

function walk(dir) {
  return readdirSync(dir).flatMap((n) => (statSync(join(dir, n)).isDirectory() ? walk(join(dir, n)) : [join(dir, n)]));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [cmd, a, b, c] = process.argv.slice(2);
  if (cmd === "collect") {
    const root = fileURLToPath(new URL("../src-tauri/target", import.meta.url));
    const bundles = walk(root).filter((p) => p.includes("/bundle/") || p.includes("\\bundle\\"));
    mkdirSync(b, { recursive: true });
    for (const k of KINDS) {
      const f = bundles.find((p) => p.endsWith(k.end));
      if (!f) continue;
      copyFileSync(f, join(b, assetName(a, k.ext)));
      if (existsSync(f + ".sig")) copyFileSync(f + ".sig", join(b, assetName(a, k.ext) + ".sig"));
      console.log("collect:", f);
    }
  } else if (cmd === "latest") {
    const names = readdirSync(a);
    const sigs = Object.fromEntries(names.filter((n) => n.endsWith(".sig")).map((n) => [n, readFileSync(join(a, n), "utf8")]));
    writeFileSync(join(a, "latest.json"), JSON.stringify(latest(names, sigs, b, c, new Date().toISOString()), null, 2));
  } else {
    console.error("usage: release.mjs collect <platform> <out> | latest <dir> <version> <repo>");
    process.exit(2);
  }
}
