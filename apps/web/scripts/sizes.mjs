// The control size check: every visible interactive control on every route is exactly
// --control-h (32px) tall, at 1440 and 390 wide, and every button, tab and segment (allowlisted
// ones too) has the same font weight: no button is bold. Runs against a live daemon (apps/web/scripts/sizes.sh
// starts `smithy daemon --demo` with a project and sessions) and exits 1 on any other height.
// It also checks two page widths, lists and the rest: at 1920 every page's column stands in the middle, as wide as
// the others of its kind, with the head title on its left edge.
// Waits on selectors, never networkidle: the event stream keeps the network busy.
// SIZES_WIDTHS=1440,390 walks only those windows. SIZES_BROWSER=webkit (or firefox) runs it in that engine instead of chromium; an uncaught page
// error fails the check in any engine.
// Usage: node scripts/sizes.mjs <url-with-#token> [screenshot-dir]
import * as engines from "playwright";

const [url, shots] = process.argv.slice(2);
if (!url) {
  console.error("usage: node scripts/sizes.mjs <url> [screenshot-dir]");
  process.exit(2);
}
const H = 32;
// Besides the interactive elements: a multi-select's field, and an empty state's command box
// (it sits beside its copy button).
const CONTROLS =
  'button, a[role="button"], input, select, [role="tab"], [role="combobox"], .sph-combobox__control, .empty-cmd code';
// ALLOW is every control that is not a 32px control on purpose, each with its reason.
const ALLOW = [
  // Checkboxes and switches are square marks next to their label, not a control in a row.
  'input[type="checkbox"]',
  '[role="switch"]',
  // The phone tab bar: a 52px touch target with its icon above the label (iOS/Android pattern).
  ".tabbar button",
  // Whole-row buttons in a list (an agent with its detail line, a recent session with its
  // project): a row of text, not a control in a row of controls.
  ".row2",
  ".sph-conversation-list *",
  ".pj-main",
  // Parts inside a 32px multi-select field (the field is measured): its chips and caret.
  ".sph-combobox__control *",
  // Day cells of the activity heatmap: a chart's marks, sized by the chart.
  ".sph-heatmap__cell",
  // The status bar's mode and limits: text in the 26px bar, the bar's full height, no pill.
  ".statusbar .sph-popover__trigger",
];

const engine = process.env.SIZES_BROWSER || "chromium";
if (!engines[engine]?.launch) {
  console.error(`SIZES_BROWSER: no Playwright engine ${engine}`);
  process.exit(2);
}
// WebKit reports the requests and CSS preloads a reload cuts off as errors of the page being left;
// the walk reloads often, and a page that is gone shows nothing. It also reports Sephiro's
// ChatInput autosize (WebKit has no field-sizing) as a ResizeObserver loop now and then: the
// rest is delivered on the next frame, so it is not a failure.
const UNLOAD =
  engine === "webkit" ? /due to access control checks|^Unable to preload CSS|^ResizeObserver loop completed/ : /(?!)/;
// SIZES_WIDTHS=1440,390 walks only those windows (CI runs one per job); default is all three.
const ALL = [
  [1440, 900],
  [1024, 640],
  [390, 844],
];
const only = (process.env.SIZES_WIDTHS ?? "").split(",").filter(Boolean).map(Number);
const VIEWPORTS = only.length ? ALL.filter(([w]) => only.includes(w)) : ALL;
const browser = await engines[engine].launch(
  engine === "chromium" && process.env.DEMO_CHROME ? { executablePath: process.env.DEMO_CHROME } : {},
);
const base = url.replace(/#.*/, "").replace(/\/?$/, "/");
const failures = [];
const sections = [];
const allowed = new Set();
let checked = 0;
const BUTTONS = 'button, a[role="button"], [role="tab"], .sph-button, .sph-icon-button, .sph-segmented-control__option';
const weights = new Map();

async function measure(page, name) {
  await page.waitForTimeout(400);
  // Let entrances finish before measuring, 2s at most.
  await page.evaluate(() =>
    Promise.race([
      Promise.all(
        document
          .getAnimations()
          .filter((a) => a.effect?.getComputedTiming().endTime !== Infinity)
          .map((a) => a.finished.catch(() => {})),
      ),
      new Promise((r) => setTimeout(r, 2000)),
    ]),
  );
  const bad = await page.evaluate(
    ([sel, allow, h, bsel]) => {
      const out = [];
      let n = 0;
      for (const el of document.querySelectorAll(sel)) {
        const r = el.getBoundingClientRect();
        const cs = getComputedStyle(el);
        if (
          !r.width ||
          !r.height ||
          cs.visibility === "hidden" ||
          cs.display === "none" ||
          el.closest("[hidden],[inert]")
        )
          continue;
        if (cs.position === "absolute" && (cs.clipPath === "inset(50%)" || r.width <= 1)) continue;
        const a = allow.find((x) => el.matches(x));
        if (a) window.__allowed = [...new Set([...(window.__allowed ?? []), a])];
        if (el.matches('input[type="hidden"]') || a) continue;
        n++;
        // The layout height, so an entrance still scaling its dialog in never measures it short.
        const got = Math.round((el instanceof HTMLElement ? el.offsetHeight : r.height) * 100) / 100;
        if (Math.abs(got - h) > 0.5) {
          const label = (el.getAttribute("aria-label") || el.textContent || el.getAttribute("placeholder") || "")
            .trim()
            .replace(/\s+/g, " ")
            .slice(0, 40);
          out.push(
            `${el.tagName.toLowerCase()}${el.className && typeof el.className === "string" ? "." + el.className.trim().split(/\s+/).join(".") : ""} "${label}" ${got}px`,
          );
        }
      }
      const w = {};
      for (const el of document.querySelectorAll(bsel)) {
        if (!el.getBoundingClientRect().width || el.closest("[hidden],[inert]")) continue;
        const label = (el.getAttribute("aria-label") || el.textContent || "").trim().replace(/\s+/g, " ").slice(0, 30);
        (w[getComputedStyle(el).fontWeight] ??= []).push(
          `${el.tagName.toLowerCase()}.${String(el.className).trim().split(/\s+/).join(".")} "${label}"`,
        );
      }
      return { n, out, allowed: window.__allowed ?? [], w };
    },
    [CONTROLS, ALLOW, H, BUTTONS],
  );
  for (const [k, v] of Object.entries(bad.w)) if (!weights.has(k)) weights.set(k, `${name}: ${v[0]} (${v.length})`);
  checked += bad.n;
  for (const a of bad.allowed) allowed.add(a);
  if (bad.out.length) failures.push(`${name}:\n    ${bad.out.join("\n    ")}`);
  console.log(`${bad.out.length ? "FAIL" : "ok  "} ${name} (${bad.n} controls)`);
  // No horizontal scrollbar on the page frame: the window, the main scroller, the sidebars and
  // the settings side list are never wider than their box.
  const wide = await page.evaluate(() =>
    [document.documentElement, ...document.querySelectorAll(".scroll, .main, .side, .set-tabs .sph-tabs__list")]
      .filter(
        (e) =>
          e.getBoundingClientRect().width &&
          e.scrollWidth > e.clientWidth + 1 &&
          getComputedStyle(e).overflowX !== "hidden" &&
          getComputedStyle(e).overflowX !== "clip",
      )
      .map(
        (e) =>
          `${e.tagName.toLowerCase()}.${String(e.className).trim().split(/\s+/).join(".")} ${e.scrollWidth} > ${e.clientWidth}`,
      ),
  );
  if (wide.length) failures.push(`${name}: scrolls sideways: ${wide.join("; ")}`);
  if (shots) await page.screenshot({ path: `${shots}/${name.replace(/[^\w@-]+/g, "_")}.png` });
}

try {
  // The settings sections come from a wide window's side list (a phone has none).
  {
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, colorScheme: "dark" });
    await page.goto(url, { waitUntil: "domcontentloaded" });
    await page.goto(base + "#/settings", { waitUntil: "domcontentloaded" });
    await page
      .locator(".set-nav a")
      .first()
      .waitFor({ timeout: 20000 })
      .catch(() => {});
    sections.push(
      ...(await page
        .locator('.set-nav a[href^="#/settings/"]')
        .evaluateAll((as) => as.map((a) => a.getAttribute("href").split("/").pop()))),
    );
    if (!sections.length) failures.push("settings: no section links in .set-nav");
    await page.close();
  }
  for (const [w, hgt] of VIEWPORTS) {
    const page = await browser.newPage({ viewport: { width: w, height: hgt }, colorScheme: "dark" });
    // Playwright's WebKit has no push service: pushManager.getSubscription() freezes the page
    // (Settings > Notifications), so the walk sees the "no Web Push here" state instead.
    if (engine === "webkit") await page.addInitScript(() => delete globalThis.PushManager);
    page.on(
      "pageerror",
      (e) =>
        UNLOAD.test(e.message) || failures.push(`${engine}@${w} ${new URL(page.url()).hash}: page error: ${e.message}`),
    );
    const goto = async (hash, wait = "main") => {
      await page.goto(base + hash, { waitUntil: "domcontentloaded" });
      await page
        .locator(wait)
        .first()
        .waitFor({ timeout: 20000 })
        .catch(() => failures.push(`${hash}@${w}: never showed ${wait}`));
    };
    await page.goto(url, { waitUntil: "domcontentloaded" });
    await goto("#/new", ".ns-opts, textarea");
    await measure(page, `new@${w}`);
    await page.keyboard.press("Control+k");
    await page.getByRole("dialog").first().waitFor({ timeout: 10000 });
    await measure(page, `palette@${w}`);
    await page.keyboard.press("Escape");
    if (w >= 1024) {
      // The sidebar: a hovered session row keeps its title and age, and its archive button covers
      // neither (the title truncates to make room).
      {
        const row = page.locator(".side .sessrow").first();
        await row.waitFor({ timeout: 20000 });
        await row.hover();
        await page.waitForTimeout(300);
        await measure(page, `sidebar-hover@${w}`);
        const bad = await row.evaluate((r) => {
          const b = r.querySelector(".arch").getBoundingClientRect();
          const out = [];
          for (const t of r.querySelectorAll(".sess .t, .sess .age")) {
            const x = t.getBoundingClientRect();
            if (getComputedStyle(t).visibility === "hidden" || !x.width) out.push(`${t.className} hidden`);
            else if (x.right > b.left + 0.5)
              out.push(`${t.className} runs under the archive button (${Math.round(x.right)} > ${Math.round(b.left)})`);
          }
          return out;
        });
        if (bad.length) failures.push(`sidebar-hover@${w}: ${bad.join("; ")}`);
      }
    }

    const token = new URLSearchParams(url.split("#")[1] ?? "").get("token") ?? "";
    const id = await fetch(base + "v1/sessions", { headers: { Authorization: "Bearer " + token } })
      .then((r) => r.json())
      .then((j) => j.sessions?.[0]?.id ?? "");
    if (!id) throw new Error("no session to open: seed the daemon with one");
    await goto("#/s/" + encodeURIComponent(id), "textarea");
    await measure(page, `session@${w}`);
    if (w >= 1280) {
      // The side panel sits on the bench like the sidebar: no fill of its own.
      if (!(await page.locator(".app.with-rail").count())) await page.locator(".head .rail-toggle").click();
      await page.locator(".app.with-rail > .rail").waitFor({ timeout: 10000 });
      const bg = await page.evaluate(() => getComputedStyle(document.querySelector(".app > .rail")).backgroundColor);
      if (bg !== "rgba(0, 0, 0, 0)") failures.push(`side panel@${w}: background ${bg}, want none`);
    }
    if (w < 720) {
      // The phone composer row fits from 320 to 430 wide: nothing past the row's edges, no two
      // controls overlapping, no label running past its control.
      for (const pw of [320, 390, 430]) {
        await page.setViewportSize({ width: pw, height: hgt });
        await page.waitForTimeout(200);
        const bad = await page.evaluate(() => {
          const row = document.querySelector(".composer .row");
          if (!row) return ["no .composer .row"];
          const out = [],
            rr = row.getBoundingClientRect();
          const name = (e) =>
            `${e.tagName.toLowerCase()}.${String(e.className).trim().split(/\s+/).join(".")} "${(e.textContent || e.getAttribute("aria-label") || "").trim().slice(0, 24)}"`;
          if (row.scrollWidth > row.clientWidth + 1) out.push(`row scrolls ${row.scrollWidth} > ${row.clientWidth}`);
          const kids = [...row.querySelectorAll(":scope > *, :scope > * > .pill")].filter(
            (e) => e.getBoundingClientRect().width && !e.classList.contains("sp") && !e.querySelector(".pill"),
          );
          const boxes = kids.map((e) => [e, e.getBoundingClientRect()]);
          for (const [e, r] of boxes) {
            if (r.left < rr.left - 0.5 || r.right > rr.right + 0.5)
              out.push(
                `${name(e)} outside the row (${Math.round(r.left)}-${Math.round(r.right)} of ${Math.round(rr.left)}-${Math.round(rr.right)})`,
              );
            for (const t of e.querySelectorAll("*")) {
              const x = t.getBoundingClientRect();
              if (!x.width || getComputedStyle(t).display === "none") continue;
              const clip = t.closest(".pk + .pk") ?? e;
              const c = clip === e ? r : clip.getBoundingClientRect();
              if (x.left < r.left - 0.5 || (x.right > c.right + 0.5 && getComputedStyle(clip).overflow !== "hidden"))
                out.push(`${name(t)} runs past ${name(e)}`);
            }
          }
          for (let i = 0; i < boxes.length; i++)
            for (let j = i + 1; j < boxes.length; j++) {
              const [a, ra] = boxes[i],
                [b, rb] = boxes[j];
              if (ra.left < rb.right - 0.5 && rb.left < ra.right - 0.5) out.push(`${name(a)} overlaps ${name(b)}`);
            }
          return out;
        });
        if (bad.length) failures.push(`composer-row@${pw}: ${bad.join("; ")}`);
        console.log(`${bad.length ? "FAIL" : "ok  "} composer-row@${pw}`);
        if (shots) await page.screenshot({ path: `${shots}/composer-row_${pw}.png` });
      }
      await page.setViewportSize({ width: w, height: hgt });
    }
    await page.locator("textarea").first().fill("/btw what changed?");
    await page.locator("textarea").first().press("Enter");
    await page.locator(".btw").first().waitFor({ timeout: 10000 });
    await measure(page, `btw@${w}`);
    await page.reload({ waitUntil: "domcontentloaded" });
    // The session tools: /files (and its folder search), /pr and /commits (and a commit opened from
    // it), each a dialog over the session.
    for (const [cmd, wait, name] of [
      ["/files", ".fx-tree", "files"],
      ["/pr", ".pr-bar", "pr"],
      ["/commits", ".cm-row", "commits"],
    ]) {
      await page.locator("textarea").first().waitFor({ timeout: 20000 });
      await page.locator("textarea").first().fill(cmd);
      await page.locator("textarea").first().press("Enter");
      await page
        .locator(wait)
        .first()
        .waitFor({ timeout: 10000 })
        .catch(() => failures.push(`${name}@${w}: never showed ${wait}`));
      await measure(page, `${name}@${w}`);
      if (name === "files") {
        await page.keyboard.press("Control+Shift+F");
        await page.locator(".fx-jump input").first().fill("smithy");
        await measure(page, `files-search@${w}`);
      }
      if (name === "commits") {
        await page.locator(".cm-row").first().dblclick();
        await page
          .locator(".cm-msg")
          .first()
          .waitFor({ timeout: 10000 })
          .catch(() => failures.push(`commit@${w}: never showed .cm-msg`));
        await measure(page, `commit@${w}`);
      }
      await page.reload({ waitUntil: "domcontentloaded" });
    }
    await page.reload({ waitUntil: "domcontentloaded" });

    for (const [hash, wait] of [
      ["#/sessions", ".sess-page"],
      ["#/decisions", "main .page"],
      ["#/board", "main .page"],
      ["#/usage", "main .page"],
      ["#/bench", "main .page"],
      ["#/bots", "main .page"],
      ["#/bots/smithy", "main .page"],
      ["#/automations/workflows", "main .page"],
      ["#/automations/cron", "main .page"],
      ["#/memory", "main .page"],
      ["#/projects", "main .page"],
    ]) {
      await goto(hash, wait);
      await measure(page, `${hash.slice(2).replace("/", "-")}@${w}`);
    }
    await goto("#/stats", "main .fg");
    await measure(page, `stats@${w}`);
    await page.getByRole("tab", { name: "Agents", exact: true }).click();
    await page.locator(".fg-open").first().waitFor({ timeout: 10000 });
    await measure(page, `stats-agents@${w}`);
    // Plans: the list, a plan (tasks and spec) and a task file, from the demo daemon's plans.
    await goto("#/plans", "main .pl-name");
    await measure(page, `plans@${w}`);
    await page.locator("main .pl-name").first().click();
    await page.locator("main .pl-doc").first().waitFor({ timeout: 10000 });
    await measure(page, `plan@${w}`);
    await page.locator("main .pl-sec .pl-task").first().click();
    await page.locator("main .pl-file-page").first().waitFor({ timeout: 10000 });
    await measure(page, `plan-file@${w}`);
    await goto("#/automations/workflows", "main .page");
    await page.getByRole("button", { name: "New automation" }).click();
    await page.getByRole("dialog").first().waitFor({ timeout: 10000 });
    await measure(page, `automation-drawer@${w}`);

    for (const s of sections) {
      await goto("#/settings/" + s, ".set-body");
      await page.waitForTimeout(300);
      await measure(page, `settings-${s}@${w}`);
    }
    if (w > 760) {
      // The settings side list fits the window and scrolls on its own: its last section (Doctor)
      // is reachable without scrolling the page, on a window shorter than the list.
      await page.setViewportSize({ width: w, height: 600 });
      await goto("#/settings/" + sections[0], ".set-body");
      const miss = await page.evaluate(() => {
        const l = document.querySelector(".set-nav");
        l.scrollTop = l.scrollHeight;
        const t = [...l.querySelectorAll("a")].pop().getBoundingClientRect();
        return t.bottom > innerHeight + 0.5 || t.top < 0
          ? `last section at ${Math.round(t.top)}-${Math.round(t.bottom)}, window ${innerHeight}`
          : "";
      });
      if (miss) failures.push(`settings-nav@${w}: ${miss}`);
      await page.setViewportSize({ width: w, height: hgt });
    }
    await page.close();
  }
  // Two page widths, lists (.narrow) and the rest: at 1920 wide every page's content column (the .page box
  // inside its padding) is in the middle of the sheet and as wide as the others of its kind, and its head
  // title starts at the same left edge, ±1px.
  {
    const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, colorScheme: "dark" });
    await page.goto(url, { waitUntil: "domcontentloaded" });
    const cols = [];
    for (const [hash, wait] of [
      ["#/sessions", ".sess-page"],
      ["#/decisions", "main .page"],
      ["#/bots", "main .page"],
      ["#/board", "main .page"],
      ["#/stats", "main .fg"],
      ["#/usage", "main .page"],
      ["#/plans", "main .pl-name"],
      ["#/projects", "main .page"],
      ["#/automations/workflows", "main .page"],
      ["#/memory", "main .page"],
      ["#/settings/notify", ".set-body"],
      ["#/settings/servers", ".set-body"],
    ]) {
      await page.goto(base + hash, { waitUntil: "domcontentloaded" });
      await page
        .locator(wait)
        .first()
        .waitFor({ timeout: 20000 })
        .catch(() => failures.push(`width ${hash}: never showed ${wait}`));
      await page.waitForTimeout(300);
      cols.push([
        hash,
        await page.evaluate(() => {
          const p = document.querySelector("main .page"),
            cs = getComputedStyle(p),
            r = p.getBoundingClientRect();
          const left = r.left + parseFloat(cs.paddingLeft),
            width = r.width - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
          const h = document.querySelector(".head h1").getBoundingClientRect().left;
          const m = document.querySelector(".main").getBoundingClientRect();
          return {
            kind: p.classList.contains("narrow") ? "list" : "full",
            left: Math.round(left),
            width: Math.round(width),
            head: Math.round(h),
            off: Math.round(left + width / 2 - m.left - m.width / 2),
          };
        }),
      ]);
    }
    for (const kind of ["list", "full"]) {
      const same = cols.filter(([, c]) => c.kind === kind);
      const [h0, c0] = same[0];
      for (const [hash, c] of same) {
        if (Math.abs(c.width - c0.width) > 1 || Math.abs(c.off) > 1 || Math.abs(c.head - c.left) > 1)
          failures.push(
            `width ${hash}@1920: column ${c.left}+${c.width}, ${c.off} off the middle, title at ${c.head}; ${h0} is ${c0.width} wide`,
          );
      }
      console.log(`${kind} pages at 1920: ${c0.left}+${c0.width} on ${same.length}`);
    }
    await page.close();
  }
} finally {
  await browser.close();
}
console.log(`\n${checked} controls checked; allowlist entries in use: ${[...allowed].join(", ") || "none"}`);
if (weights.size > 1)
  failures.push(
    `buttons in more than one font weight (one each):\n    ${[...weights].map(([k, v]) => `${k}: ${v}`).join("\n    ")}`,
  );
else console.log(`every button is font-weight ${[...weights.keys()][0]}`);
if (failures.length) {
  console.error(`\ncontrols not ${H}px tall:\n  ${failures.join("\n  ")}`);
  process.exit(1);
}
console.log(`every control is ${H}px tall`);
