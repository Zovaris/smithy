// The ask panel's number badges: the ink of each digit 1-9 sits centred in its 18×18 badge within
// ±0.5px both ways, and in each 32px option row the badge, label and description, and in the head
// the state square, the question and Skip with its Esc key, share one centre line. It measures the
// rendered glyph (a 4× screenshot, its inked pixels), not the line box. Runs against a live daemon
// whose open session shows an ask panel (the url opens that session).
// Usage: node scripts/badgecenter.mjs <daemon-url-with-#token> <session-id-with-an-ask> [dark|light]
import { chromium } from "playwright";

const [url, sid, mode = "dark"] = process.argv.slice(2);
if (!url || !sid) {
  console.error("usage: node scripts/badgecenter.mjs <url> <session-id> [dark|light]");
  process.exit(2);
}
const b = await chromium.launch();
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: mode, deviceScaleFactor: 4 });
const p = await ctx.newPage();
await p.goto(url);
await p.evaluate((m) => localStorage.setItem("smithy.mode", m), mode);
await p.goto(new URL(url).origin + "/#/s/" + sid);
await p.reload();
await p.locator(".askp .opt .kb").first().waitFor({ timeout: 20000 });
await p.mouse.move(0, 0);
// Nine badges with the panel's own CSS: the first row's badge cloned with each digit.
await p.evaluate(() => {
  const kb = document.querySelector(".askp .opt .kb");
  const row = document.createElement("div");
  row.id = "kb9";
  row.className = "opt";
  row.style.cssText = "display:flex;gap:12px;background:var(--t-card)";
  for (let i = 1; i <= 9; i++) {
    const k = kb.cloneNode();
    k.textContent = String(i);
    row.append(k);
  }
  document.querySelector(".askp .opts").prepend(row);
});
const fails = [];
// ink is the inked box of an element's screenshot in CSS px: pixels far from the badge's fill.
async function ink(loc) {
  const png = (await loc.screenshot()).toString("base64");
  return p.evaluate(async (src) => {
    const im = new Image();
    im.src = "data:image/png;base64," + src;
    await im.decode();
    const c = new OffscreenCanvas(im.width, im.height),
      g = c.getContext("2d");
    g.drawImage(im, 0, 0);
    const d = g.getImageData(0, 0, im.width, im.height).data;
    const at = (x, y) => (y * im.width + x) * 4;
    const bg = at(Math.floor(im.width / 2), 6); // inside the border, above the digit
    const far = (i) => Math.abs(d[i] - d[bg]) + Math.abs(d[i + 1] - d[bg + 1]) + Math.abs(d[i + 2] - d[bg + 2]) > 90;
    let x0 = 1e9,
      y0 = 1e9,
      x1 = -1,
      y1 = -1;
    const m = 8; // skip the 1px border (4 device px) and its antialiasing
    for (let y = m; y < im.height - m; y++)
      for (let x = m; x < im.width - m; x++)
        if (far(at(x, y))) {
          x0 = Math.min(x0, x);
          x1 = Math.max(x1, x);
          y0 = Math.min(y0, y);
          y1 = Math.max(y1, y);
        }
    return { w: im.width / 4, h: im.height / 4, cx: (x0 + x1 + 1) / 8, cy: (y0 + y1 + 1) / 8 };
  }, png);
}
const out = [];
const kbs = p.locator("#kb9 .kb");
for (let i = 0; i < 9; i++) {
  const r = await ink(kbs.nth(i));
  const dx = +(r.cx - r.w / 2).toFixed(2),
    dy = +(r.cy - r.h / 2).toFixed(2);
  out.push([i + 1, dx, dy]);
  if (Math.abs(dx) > 0.5 || Math.abs(dy) > 0.5) fails.push(`digit ${i + 1}: ink centre off by ${dx},${dy}px`);
}
await p.evaluate(() => document.getElementById("kb9").remove());
// One centre line per row: badge, label, description; the meta line: square, origin or topic,
// progress, Skip, Esc. The question starts on the option labels' x, 8px under the meta line and
// 8 to 10px over the first row.
const lines = await p.evaluate(() => {
  const mid = (e) => {
    const r = e.getBoundingClientRect();
    return r.top + r.height / 2;
  };
  const text = (e) => {
    const g = document.createRange();
    g.selectNodeContents(e);
    const r = g.getBoundingClientRect();
    return r.top + r.height / 2;
  };
  const rows = [...document.querySelectorAll(".askp .opt:not(.cmd)")].map((o) => ({
    row: mid(o),
    h: o.getBoundingClientRect().height,
    parts: [
      mid(o.querySelector(".kb")),
      text(o.querySelector(".l")),
      ...(o.querySelector(".h") ? [text(o.querySelector(".h"))] : []),
    ],
  }));
  const hd = document.querySelector(".askp .hd");
  const meta = [".mk", ".from", ".chip", ".cnt", ".verb", ".verb .kb"].map((q) => hd.querySelector(q)).filter(Boolean);
  const head = { row: mid(hd), parts: meta.map((e) => (e.matches(".from, .chip, .cnt") ? text(e) : mid(e))) };
  const qt = document.querySelector(".askp .qt"),
    g = document.createRange();
  g.selectNodeContents(qt);
  const qr = g.getBoundingClientRect(),
    first = document.querySelector(".askp .opt:not(.cmd)");
  const lr = document.createRange();
  lr.selectNodeContents(first.querySelector(".l"));
  const gap = {
    above: qt.getBoundingClientRect().top - hd.getBoundingClientRect().bottom,
    below: first.getBoundingClientRect().top - qt.getBoundingClientRect().bottom,
    dx: qr.left - lr.getBoundingClientRect().left,
    width: qt.getBoundingClientRect().width,
  };
  return { rows, head, gap };
});
for (const [i, r] of lines.rows.entries()) {
  if (r.h !== 32) fails.push(`row ${i + 1} is ${r.h}px, not 32`);
  for (const c of r.parts)
    if (Math.abs(c - r.row) > 0.5)
      fails.push(`row ${i + 1}: a part's centre is ${(c - r.row).toFixed(2)}px off the row's`);
}
for (const c of lines.head.parts)
  if (Math.abs(c - lines.head.row) > 1)
    fails.push(`meta line: a part's centre is ${(c - lines.head.row).toFixed(2)}px off`);
const gp = lines.gap;
if (Math.abs(gp.above - 8) > 0.5) fails.push(`question sits ${gp.above}px under the meta line, not 8`);
if (gp.below < 7.5 || gp.below > 10.5) fails.push(`question sits ${gp.below}px over the first row, not 8 to 10`);
if (Math.abs(gp.dx) > 0.5) fails.push(`question starts ${gp.dx.toFixed(2)}px off the option labels`);
console.log(
  JSON.stringify({
    digits: out,
    rows: lines.rows.map((r) => r.parts.map((c) => +(c - r.row).toFixed(2))),
    head: lines.head.parts.map((c) => +(c - lines.head.row).toFixed(2)),
    gap: gp,
  }),
);
await b.close();
if (fails.length) {
  console.error(fails.join("\n"));
  process.exit(1);
}
console.log("badges and rows centred");
