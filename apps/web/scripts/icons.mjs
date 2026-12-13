// Renders every smithy icon from the mark (smithy-web's public/mark.svg, one colour): the desktop
// app's icons (PNG, .icns, .ico, the Icon Composer layer and the tray template), the web's PNG icons
// and the favicon. The desktop icons are a dark rounded badge on the 824px macOS grid (transparent
// corners); the web's PNG icons are full-bleed squares (the browsers mask them). The canvas sizes
// are the ones the shipped files use.
// Usage (from apps/web/): node scripts/icons.mjs   (needs macOS iconutil for the .icns)
import { fileURLToPath } from "node:url";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { crc32, deflateSync } from "node:zlib";
import { join } from "node:path";
import { chromium } from "playwright";

const root = fileURLToPath(new URL("../../../", import.meta.url));
const tauri = join(root, "apps/desktop/src-tauri/icons");
const pub = join(root, "apps/web/public");

// The mark: the anvil with a diamond on top, in the one brand colour. The paths are smithy-web's
// public/mark.svg verbatim, on a 36 box; the anvil spans x 1-35 and y 0-32, so its centre is (18, 16).
const MARK = "#ff7b40";
const PATHS = '<path d="M1 4h6l12 12L31 4h4v6L23 22l4 4h7v6H2v-6h8l4-4L1 10z"/><path d="m18 0 5 5-5 5-5-5z"/>';
const APP_BG = "#1d1d20",
  WEB_BG = "#141415";

// mark draws the mark centred on a 1024 canvas, `w` units wide, in `fill`.
function mark(w, fill = MARK) {
  const s = w / 34;
  return `<g transform="translate(${512 - 18 * s} ${512 - 16 * s}) scale(${s})" fill="${fill}">${PATHS}</g>`;
}
// app: the desktop icon, a dark rounded badge (824 of 1024, radius 184) with the mark at half its width.
const app = (px) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="${px}" height="${px}"><rect x="100" y="100" width="824" height="824" rx="184" fill="${APP_BG}"/>${mark(512)}</svg>`;
// web: the full-bleed dark square of the PWA and the iOS icon, the mark at half its width.
const web = (px) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="${px}" height="${px}"><rect width="1024" height="1024" fill="${WEB_BG}"/>${mark(512)}</svg>`;
// Tray template: black on transparent, the mark at 60% of its width (macOS tints it).
const tray = (px) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="${px}" height="${px}">${mark(614, "#000")}</svg>`;

const browser = await chromium.launch();
const page = await browser.newPage({ deviceScaleFactor: 1 });
// png rasterizes svg at px and writes an 8-bit RGBA PNG (Tauri refuses icons without alpha, and
// screenshots of opaque art come out RGB).
async function png(svg, px, path) {
  await page.setViewportSize({ width: px, height: px });
  await page.setContent(`<body style="margin:0;background:transparent">${svg}</body>`);
  const rgba = await page.evaluate(
    async ({ svg, px }) => {
      const img = new Image();
      img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
      await img.decode();
      const c = document.createElement("canvas");
      c.width = c.height = px;
      const x = c.getContext("2d");
      x.drawImage(img, 0, 0, px, px);
      return Array.from(x.getImageData(0, 0, px, px).data);
    },
    { svg, px },
  );
  const raw = Buffer.alloc((px * 4 + 1) * px);
  for (let y = 0; y < px; y++) Buffer.from(rgba.slice(y * px * 4, (y + 1) * px * 4)).copy(raw, y * (px * 4 + 1) + 1);
  const chunk = (type, data) => {
    const b = Buffer.alloc(12 + data.length);
    b.writeUInt32BE(data.length, 0);
    b.write(type, 4, "ascii");
    data.copy(b, 8);
    b.writeUInt32BE(crc32(Buffer.concat([Buffer.from(type, "ascii"), data])), 8 + data.length);
    return b;
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(px, 0);
  ihdr.writeUInt32BE(px, 4);
  ihdr.writeUInt8(8, 8);
  ihdr.writeUInt8(6, 9);
  const out = Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    chunk("IHDR", ihdr),
    chunk("IDAT", deflateSync(raw, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
  writeFileSync(path, out);
  return out;
}
try {
  await png(app(32), 32, join(tauri, "32x32.png"));
  await png(app(128), 128, join(tauri, "128x128.png"));
  await png(app(256), 256, join(tauri, "128x128@2x.png"));
  await png(app(512), 512, join(tauri, "icon.png"));
  await png(tray(18), 18, join(tauri, "tray.png"));
  await png(tray(36), 36, join(tauri, "tray@2x.png"));
  await png(web(192), 192, join(pub, "icon-192.png"));
  await png(web(512), 512, join(pub, "icon-512.png"));
  await png(web(180), 180, join(pub, "apple-touch-icon.png"));

  // .icns through iconutil.
  const set = join(mkdtempSync(join(tmpdir(), "smithy-icns-")), "icon.iconset");
  execFileSync("mkdir", ["-p", set]);
  for (const s of [16, 32, 128, 256, 512]) {
    await png(app(s), s, join(set, `icon_${s}x${s}.png`));
    await png(app(s * 2), s * 2, join(set, `icon_${s}x${s}@2x.png`));
  }
  execFileSync("iconutil", ["-c", "icns", set, "-o", join(tauri, "icon.icns")]);
  rmSync(join(set, ".."), { recursive: true, force: true });

  // .ico: PNG entries (Vista and later read them).
  const sizes = [16, 32, 48, 256];
  const imgs = [];
  for (const s of sizes) imgs.push(await png(app(s), s, join(tmpdir(), `smithy-ico-${s}.png`)));
  const head = Buffer.alloc(6 + 16 * sizes.length);
  head.writeUInt16LE(0, 0);
  head.writeUInt16LE(1, 2);
  head.writeUInt16LE(sizes.length, 4);
  let off = head.length;
  sizes.forEach((s, i) => {
    const e = 6 + 16 * i;
    head.writeUInt8(s >= 256 ? 0 : s, e);
    head.writeUInt8(s >= 256 ? 0 : s, e + 1);
    head.writeUInt16LE(1, e + 4);
    head.writeUInt16LE(32, e + 6);
    head.writeUInt32LE(imgs[i].length, e + 8);
    head.writeUInt32LE(off, e + 12);
    off += imgs[i].length;
  });
  writeFileSync(join(tauri, "icon.ico"), Buffer.concat([head, ...imgs]));
} finally {
  await browser.close();
}

// The favicon: the mark as an SVG (browsers scale it; the colour reads on light and dark tabs).
writeFileSync(
  join(pub, "favicon.svg"),
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 36 36" fill="${MARK}">${PATHS}</svg>\n`,
);
// Icon Composer layer (macOS 26): the mark alone; the .icon file gives the background fills.
writeFileSync(
  join(tauri, "smithy.icon/Assets/anvil.svg"),
  `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">${mark(512)}</svg>\n`,
);
