// The layout check (docs/design/web.md, "Verification"): walks every route of the web UI on a live
// daemon (scripts/sizes.sh starts one with sample data) and exits 1 when
// - a control is shorter than 28px, or two buttons side by side differ in height;
// - an icon alone in its button is off its centre, or an icon and its words are not on one line;
// - a page scrolls sideways, or something runs past the page's column;
// - pages do not share one column and one place for the title;
// - the page throws.
// Waits on selectors, never networkidle: the event stream keeps the network busy.
// SIZES_WIDTHS=1440,390 walks only those windows; SIZES_MODE=light the light mode. SIZES_BROWSER=webkit
// (or firefox) runs it in that engine.
// Usage: node scripts/sizes.mjs <url-with-#token> [screenshot-dir]
import * as engines from "playwright";

const [url, shots] = process.argv.slice(2);
if (!url) {
  console.error("usage: node scripts/sizes.mjs <url> [screenshot-dir]");
  process.exit(2);
}
const MIN = 28;
const engine = process.env.SIZES_BROWSER || "chromium";
if (!engines[engine]?.launch) {
  console.error(`SIZES_BROWSER: no Playwright engine ${engine}`);
  process.exit(2);
}
// WebKit reports the requests a reload cuts off as errors of the page being left, and now and then a
// ResizeObserver loop, which the next frame delivers.
const NOISE = /due to access control checks|^Unable to preload CSS|^ResizeObserver loop completed/;
const ALL = [1440, 1024, 390, 1920];
const only = (process.env.SIZES_WIDTHS ?? "").split(",").filter(Boolean).map(Number);
const widths = only.length ? only : ALL;
const PAGES = [
  ..."decisions sessions bots projects board plans automations automations/cron memory agents skills tools apps".split(
    " ",
  ),
  ..."stats usage bench import newbot components".split(" "),
];
const base = url.replace(/#.*/, "").replace(/\/?$/, "/");
const token = new URLSearchParams(url.split("#")[1] ?? "").get("token") ?? "";
const browser = await engines[engine].launch(
  engine === "chromium" && process.env.DEMO_CHROME ? { executablePath: process.env.DEMO_CHROME } : {},
);
const ss = await fetch(base + "v1/sessions", { headers: { Authorization: "Bearer " + token } })
  .then((r) => r.json())
  .then((j) => j.sessions ?? []);
if (!ss.length) throw new Error("no session to open: seed the daemon with one");
const bot = ss.find((s) => s.bot);
const CHATS = [ss.find((s) => !s.bot), bot].filter(Boolean).map((s) => "s/" + encodeURIComponent(s.id));

// look runs in the page: what is wrong with what is on screen, and how much it looked at.
function look(min) {
  const out = [];
  let n = 0;
  const name = (e) =>
    `${e.tagName.toLowerCase()}.${String(e.className?.baseVal ?? e.className)
      .trim()
      .split(/\s+/)
      .slice(0, 3)
      .join(
        ".",
      )} "${(e.getAttribute("aria-label") || e.textContent || e.getAttribute("placeholder") || "").trim().replace(/\s+/g, " ").slice(0, 28)}"`;
  const seen = (e) => {
    const s = getComputedStyle(e);
    const r = e.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && s.visibility !== "hidden" && !e.closest("[inert],[hidden],.ghost,.going");
  };
  const box = (k) => {
    if (k.nodeType === 1) return k.getBoundingClientRect();
    const g = document.createRange();
    g.selectNodeContents(k);
    return g.getBoundingClientRect();
  };
  // Charts' marks, a link inside a sentence and the switch's knob are not controls in a row.
  for (const e of document.querySelectorAll('button,a.btn,select,input:not([type="hidden"]),[role="tab"]')) {
    if (
      !seen(e) ||
      e.closest("[data-chart],.seg,.lk,.sw,label.chk,p,.prose") ||
      e.matches('.sw,[type="checkbox"],[type="radio"],[type="range"],[type="color"],[data-mark]')
    )
      continue;
    n++;
    const h = e.offsetHeight;
    // A field and the x of a chip are as tall as the box they sit in.
    const inside = e.matches("input") || (!e.textContent.trim() && e.parentElement.offsetHeight < 60);
    const host = inside ? Math.max(h, e.parentElement.offsetHeight) : h;
    if (host < min) out.push(`${name(e)} is ${host}px tall`);
    const next = e.nextElementSibling;
    if (e.matches(".btn") && next?.matches(".btn") && seen(next)) {
      const a = e.getBoundingClientRect();
      const b = next.getBoundingClientRect();
      if (Math.abs(a.top - b.top) < 8 && Math.abs(a.height - b.height) > 0.5)
        out.push(`${name(e)} and ${name(next)} differ in height (${a.height}, ${b.height})`);
    }
  }
  for (const e of document.querySelectorAll("button,a.btn,a.ib,.ic,.em,.tick,.hx,.badge,.em2>i")) {
    if (!seen(e)) continue;
    const q = e.getBoundingClientRect();
    if (q.width > 420) continue;
    const kids = [...e.childNodes].filter((k) =>
      k.nodeType === 3 ? k.data.trim() : k.nodeType === 1 && getComputedStyle(k).position !== "absolute",
    );
    if (!kids.length || kids.some((k) => !box(k).width)) continue;
    n++;
    if (kids.length === 1 && kids[0].nodeType === 1 && kids[0].tagName.toLowerCase() === "svg") {
      const k = box(kids[0]);
      const dx = (k.left + k.right - q.left - q.right) / 2;
      const dy = (k.top + k.bottom - q.top - q.bottom) / 2;
      if (Math.abs(dx) > 0.75 || Math.abs(dy) > 0.75)
        out.push(`${name(e)} icon off centre ${dx.toFixed(1)},${dy.toFixed(1)}`);
      continue;
    }
    const s = getComputedStyle(e);
    if (!/flex/.test(s.display) || !s.flexDirection.startsWith("row") || s.alignItems !== "center") continue;
    const a = kids.map(box);
    const ys = a.map((k) => (k.top + k.bottom) / 2);
    const off = Math.max(...ys) - Math.min(...ys);
    if (off > 1.01) out.push(`${name(e)} not on one line, ${off.toFixed(1)}px`);
    // A spinner's box grows as it turns.
    if (e.matches(".btn:not(.load),.badge")) {
      const l = a[0].left - q.left;
      const r = q.right - a.at(-1).right;
      if (Math.abs(l - r) > 2)
        out.push(`${name(e)} has ${l.toFixed(1)}px at one end and ${r.toFixed(1)}px at the other`);
    }
  }
  for (const e of [document.documentElement, ...document.querySelectorAll(".scroll")])
    if (
      e.getBoundingClientRect().width &&
      e.scrollWidth > e.clientWidth + 1 &&
      !/hidden|clip/.test(getComputedStyle(e).overflowX)
    )
      out.push(`${name(e).split(" ")[0]} scrolls sideways (${e.scrollWidth} > ${e.clientWidth})`);
  const col = document.querySelector(".view .page")?.getBoundingClientRect();
  if (col) {
    const over = [...document.querySelectorAll(".view .page *")].find((e) => {
      const r = e.getBoundingClientRect();
      if (!r.width || r.right <= col.right + 2) return false;
      for (let p = e.parentElement; p && !p.matches(".page"); p = p.parentElement)
        if (getComputedStyle(p).overflowX !== "visible") return false;
      return true;
    });
    if (over) out.push(`${name(over)} runs past the page's column`);
  }
  const h = document.querySelector(".view .page h1")?.getBoundingClientRect();
  const main = document.querySelector("main").getBoundingClientRect();
  return {
    n,
    out,
    col: col && [Math.round(col.left - main.left), Math.round(col.width)],
    title: h && Math.round((h.top + h.bottom) / 2),
  };
}

const failures = [];
let checked = 0;
// One tab per part of the app, at the same time: the frame with its menus and chats, the pages, the settings.
const cols = Object.fromEntries(widths.map((w) => [w, new Map()]));
async function walk(w, job) {
  const page = await browser.newPage({
    viewport: { width: w, height: w < 720 ? 844 : 900 },
    colorScheme: process.env.SIZES_MODE === "light" ? "light" : "dark",
    hasTouch: w < 720,
    reducedMotion: "reduce",
  });
  // Playwright's WebKit has no push service: pushManager.getSubscription() freezes the page.
  if (engine === "webkit") await page.addInitScript(() => delete globalThis.PushManager);
  let at = "";
  page.on("pageerror", (e) => NOISE.test(e.message) || failures.push(`${at}@${w}: page error: ${e.message}`));
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await page.locator(".dock [data-tile]").first().waitFor({ timeout: 20000 });
  const measure = async (name) => {
    await page.waitForTimeout(350);
    const r = await page.evaluate(look, MIN);
    checked += r.n;
    const bad = [...new Set(r.out)];
    if (bad.length) failures.push(`${name}@${w}:\n    ${bad.join("\n    ")}`);
    console.log(`${bad.length ? "FAIL" : "ok  "} ${name}@${w} (${r.n})`);
    if (shots) await page.screenshot({ path: `${shots}/${name.replace(/[^\w-]+/g, "_")}-${w}.png` });
    return r;
  };
  const open = async (r, wait) => {
    at = r;
    await page.evaluate((x) => (location.hash = "#/" + x), r);
    await page
      .locator(wait)
      .first()
      .waitFor({ timeout: 6000 })
      .catch(() => failures.push(`${r}@${w}: never showed ${wait}`));
  };
  await job({ page, open, measure, w }).catch((e) => failures.push(`${at}@${w}: ${e.message}`));
  await page.close();
}

const frame = async ({ page, open, measure }) => {
  await open("new", ".view textarea");
  await measure("new");
  for (const b of await page.locator(".bar button[aria-expanded]").all()) {
    if (!(await b.isVisible())) continue;
    const label = (await b.getAttribute("aria-label")) ?? (await b.textContent());
    await b.click();
    await measure("menu " + label.split(/[,:]/)[0]);
    await page.keyboard.press("Escape");
    await page.waitForTimeout(200);
  }
  await page.keyboard.press("Control+k");
  await page.locator(".pal").waitFor({ timeout: 6000 });
  await measure("search");
  await page.keyboard.press("Escape");
  for (const c of CHATS) {
    await open(c, ".view textarea");
    await measure(c === CHATS[0] ? "session" : "bot");
  }
  // What somebody new sees before the home.
  await page.route("**/v1/setup", async (r) => {
    const a = await r.fetch();
    await r.fulfill({ response: a, json: { ...(await a.json()), welcome: true } });
  });
  await page.evaluate(() => (location.hash = "#/new"));
  await page.reload({ waitUntil: "domcontentloaded" });
  for (const [i, has] of [".inp.big", ".talks .ro", ".inp.what"].entries()) {
    await page
      .locator(".met " + has)
      .first()
      .waitFor({ timeout: 6000 });
    await measure("first question " + (i + 1));
    if (i < 2) await page.locator(".met").getByRole("button", { name: "Skip" }).click();
  }
};
const pages =
  (list) =>
  async ({ open, measure, w }) => {
    for (const p of list) {
      await open(p, ".view .page h1");
      const r = await measure(p);
      if (!r.col || r.title == null) {
        failures.push(`${p}@${w}: has no page column with a title`);
        continue;
      }
      const k = `column at ${r.col[0]}, ${r.col[1]} wide, title at ${r.title}`;
      cols[w].set(k, [...(cols[w].get(k) ?? []), p]);
    }
  };
// The list of sections stands beside the page only in a wide window: read it there, then measure at w.
const settings = async ({ page, open, measure }) => {
  const size = page.viewportSize();
  await page.setViewportSize({ width: 1440, height: 900 });
  await open("setup", ".secs button");
  const secs = [];
  for (const b of await page.locator(".secs button").all()) {
    await b.click();
    secs.push(await page.evaluate(() => location.hash.slice(2)));
  }
  await page.setViewportSize(size);
  for (const x of secs) {
    await open(x, ".view .page h1");
    await measure(x);
  }
};
const half = Math.ceil(PAGES.length / 2);
await Promise.all(
  widths.flatMap((w) =>
    [frame, pages(PAGES.slice(0, half)), pages(PAGES.slice(half)), settings].map((j) => walk(w, j)),
  ),
);
await browser.close();
for (const w of widths)
  if (cols[w].size > 1)
    failures.push(
      `pages@${w} do not line up:\n    ${[...cols[w]].map(([k, v]) => `${k}: ${v.join(", ")}`).join("\n    ")}`,
    );
if (failures.length) {
  console.error(`\n${failures.length} failed:\n  ${failures.join("\n  ")}`);
  process.exit(1);
}
console.log(`${checked} things checked, all in place`);
