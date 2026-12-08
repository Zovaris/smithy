import { useEffect, useRef, useState } from "preact/hooks";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { G } from "../../components/glyphs";
import { loadSettings, setSetting } from "../../lib/actions";
import { fails } from "../../lib/notify";
import "./homebg.css";
import { ART_COUNT, artBytes, artCredit, type HomeArt, HOME_VIS_EVENT, homeArtOf, pickArt } from "../../lib/homeart";
import { drawField } from "./homefield";

// The Home background (desktop app only): a public-domain painting re-drawn as a dense colour
// stipple in a canvas after first paint. This module is imported on idle and only inside the
// desktop shell, so it never counts against the first-load budget, and the paintings come from the
// shell's bundle resources (home_art command), never the web build. Dots keep the painting's
// colour, pulled toward the theme: its ink for the body, its accent for fire. It fills the whole
// view; the new-session panel is the one solid thing on it (homebg.css). With ui.home_art off it
// draws the generated field a browser gets (homefield).

const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map((v) => (v + 0.5) / 16);

type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;
const invoke = (): Invoke | undefined => (window as { __TAURI__?: { core?: { invoke?: Invoke } } }).__TAURI__?.core?.invoke;

// Random: one painting per app launch (kept for the session, so coming back Home doesn't swap it),
// never the previous launch's. Fixed: ui.home_art's painting.
function launchArt(a: HomeArt): number {
  if (a.mode === "fixed") return a.n;
  try {
    const cur = Number(sessionStorage.getItem("smithy.art") ?? NaN);
    if (Number.isInteger(cur) && cur >= 0 && cur < ART_COUNT) return cur;
    const n = pickArt(Number(localStorage.getItem("smithy.art.last") ?? -1), Math.random());
    keepArt(n);
    return n;
  } catch {
    return pickArt(-1, Math.random());
  }
}

// keepArt makes n this launch's painting, and the one the next launch will not repeat.
function keepArt(n: number) {
  try {
    sessionStorage.setItem("smithy.art", String(n));
    localStorage.setItem("smithy.art.last", String(n));
  } catch { /* no storage: the painting lasts as long as the page */ }
}

// The bytes are decoded straight from memory (no blob: URL), so no img-src rule is in the way.
// They arrive as an ArrayBuffer over Tauri's ipc: fetch, and as a plain number array when the
// page's CSP blocks that fetch and Tauri falls back to postMessage (the app build's case on macOS).
async function loadArt(n: number): Promise<ImageBitmap> {
  const call = invoke();
  if (!call) throw new Error("no desktop shell");
  return createImageBitmap(new Blob([artBytes(await call("home_art", { n }))], { type: "image/jpeg" }));
}

// Any CSS colour (hex, rgb, oklch) to 0..255 RGB.
function rgbOf(c: string): [number, number, number] {
  const x = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
  x.fillStyle = c;
  x.fillRect(0, 0, 1, 1);
  const d = x.getImageData(0, 0, 1, 1).data;
  return [d[0], d[1], d[2]];
}

// The painting cover-fitted to a w x h grid: RGB plus luminance after auto levels.
// Per-painting midtone gamma (from the r7 audit): >1 pushes busy, bright-midtone paintings down so
// they read as a few lit shapes rather than an even mesh of dots.
const GAMMA: Record<number, number> = { 2: 1.4, 7: 1.4, 8: 1.8 };

function sample(img: ImageBitmap, w: number, h: number, gamma = 1) {
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const x = c.getContext("2d", { willReadFrequently: true })!;
  const s = Math.max(w / img.width, h / img.height);
  const dw = img.width * s, dh = img.height * s;
  x.drawImage(img, (w - dw) / 2, (h - dh) * 0.5, dw, dh);
  const d = x.getImageData(0, 0, w, h).data;
  const lum = new Float32Array(w * h);
  for (let i = 0; i < lum.length; i++) lum[i] = (0.2126 * d[i * 4] + 0.7152 * d[i * 4 + 1] + 0.0722 * d[i * 4 + 2]) / 255;
  const sorted = Float32Array.from(lum).sort();
  const lo = sorted[Math.floor(sorted.length * 0.02)], hi = sorted[Math.floor(sorted.length * 0.995)];
  for (let i = 0; i < lum.length; i++) lum[i] = Math.pow(Math.min(1, Math.max(0, (lum[i] - lo) / (hi - lo || 1))), gamma);
  return { rgb: d, lum };
}

function draw(cv: HTMLCanvasElement, img: ImageBitmap, vis: number, n: number) {
  const r = cv.getBoundingClientRect();
  if (!r.width || !r.height) return;
  const dpr = Math.min(2, devicePixelRatio || 1);
  const W = (cv.width = Math.round(r.width * dpr)), H = (cv.height = Math.round(r.height * dpr));
  const ctx = cv.getContext("2d")!;
  const cs = getComputedStyle(cv);
  const ink = rgbOf(cs.getPropertyValue("--t-text").trim() || "#888");
  const ember = rgbOf(cs.getPropertyValue("--t-ember").trim() || "#c2410c");
  const dark = document.documentElement.dataset.mode === "dark" || (!document.documentElement.dataset.mode && matchMedia("(prefers-color-scheme: dark)").matches);

  const cell = 2.5, dot = 2; // css px
  const gw = Math.ceil(r.width / cell), gh = Math.ceil(r.height / cell);
  const { rgb, lum } = sample(img, gw, gh, GAMMA[n]);
  const out = ctx.createImageData(W, H);
  const o = out.data;
  const tint = 0.22; // how far each dot leans toward the theme
  // Coverage attenuation: a painting whose dots would cover most of the view (light mode, or a
  // bright one in dark) fades so it never turns into an even grey mesh behind the panel.
  // Visibility 0 is a whisper, 60 the default look, 100 the full painting.
  const coverage = lum.reduce((sum, l) => sum + (dark ? l : 1 - l), 0) / lum.length;
  const attenuation = Math.min(1, 0.4 / (coverage || 1));
  const alpha = Math.round(255 * Math.min(1, 0.12 + 1.1 * vis) * attenuation);
  const ds = Math.round(dot * dpr);

  for (let y = 0; y < gh; y++) {
    for (let x = 0; x < gw; x++) {
      const i = y * gw + x;
      const l = lum[i];
      let R = rgb[i * 4], G = rgb[i * 4 + 1], B = rgb[i * 4 + 2];
      const warm = R > G * 1.15 && R > B * 1.3;
      const hot = l > 0.8 && warm;
      // Dark: light is ink, so density follows brightness. Light: the page is the light, so density
      // follows darkness (a multiply-style render), and the fire is laid in with accent dots.
      let p = dark ? Math.pow(l, 1.15) * 1.1 : Math.pow(1 - l, 2.2) * 1.1;
      if (hot) p = Math.max(p, 0.85);
      p *= 0.3 + vis;
      if (BAYER[(y & 3) * 4 + (x & 3)] > p) continue;
      const t = hot ? ember : ink;
      const k = hot ? 0.45 : tint;
      // Lift saturation and push brightness the right way for the mode before tinting.
      const m = (R + G + B) / 3, sat = 1.5;
      R = m + (R - m) * sat; G = m + (G - m) * sat; B = m + (B - m) * sat;
      const g = dark ? 1.25 + 0.35 * (1 - l) : 0.7;
      R = Math.min(255, Math.max(0, R * g * (1 - k) + t[0] * k));
      G = Math.min(255, Math.max(0, G * g * (1 - k) + t[1] * k));
      B = Math.min(255, Math.max(0, B * g * (1 - k) + t[2] * k));
      const px = Math.round(x * cell * dpr), py = Math.round(y * cell * dpr);
      for (let yy = py; yy < Math.min(H, py + ds); yy++) {
        for (let xx = px; xx < Math.min(W, px + ds); xx++) {
          const j = (yy * W + xx) * 4;
          o[j] = R; o[j + 1] = G; o[j + 2] = B; o[j + 3] = alpha;
        }
      }
    }
  }
  ctx.putImageData(out, 0, 0);
  cv.dataset.ready = "";
}

const still = () => matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.hasAttribute("data-still");
const ease = () => getComputedStyle(document.documentElement).getPropertyValue("--sph-ease-emphasis").trim() || "ease-out";

// swap crossfades host's other children out (from wherever they are, so a click mid-fade never
// jumps) while `next`, already appended, fades in: opacity only, 400ms, 120ms under reduced motion.
function swap(host: HTMLElement, next: HTMLElement) {
  const duration = still() ? 120 : 400, easing = ease();
  for (const o of Array.from(host.children) as HTMLElement[]) {
    if (o === next) continue;
    const from = getComputedStyle(o).opacity;
    o.getAnimations().forEach((a) => a.cancel());
    o.setAttribute("aria-hidden", "true");
    o.animate([{ opacity: from }, { opacity: 0 }], { duration, easing, fill: "forwards" }).onfinish = () => o.remove();
  }
  next.animate([{ opacity: 0 }, { opacity: 1 }], { duration, easing });
}

// HomeBg draws the background and, once a painting shows, names it in the view's corner (artist,
// title, year) beside a small button that swaps it for another: for this launch when ui.home_art
// is random, and as the new fixed painting when it is one.
export function HomeBg() {
  const ref = useRef<HTMLCanvasElement>(null);
  const credit = useRef<HTMLParagraphElement>(null);
  const text = useRef<HTMLSpanElement>(null);
  const [n, setN] = useState(-1);
  const another = useRef(() => {});
  useEffect(() => {
    const cv = ref.current;
    if (!cv) return;
    let layer = cv;
    let seq = 0;
    let spin = 0;
    let img: ImageBitmap | null = null;
    let shown = 0;
    let vis = 0;
    let alive = true;
    let off = false;
    // Off: no painting, the generated field (homefield) instead.
    const run = () => alive && (off ? drawField(layer, vis) : img && draw(layer, img, vis, shown));
    const show = async (k: number) => {
      const mine = ++seq;
      const next = await loadArt(k);
      if (!alive || mine !== seq) return;
      img = next;
      shown = k;
      setN(k);
      if (!("ready" in layer.dataset)) return run();
      const fresh = document.createElement("canvas");
      fresh.className = layer.className;
      fresh.setAttribute("aria-hidden", "true");
      layer.parentElement!.append(fresh);
      layer = fresh;
      run();
      swap(fresh.parentElement!, fresh);
    };
    void (async () => {
      const a = homeArtOf(await loadSettings().catch(() => null));
      vis = a.vis / 100;
      off = a.mode === "off";
      if (off) return void run();
      let cur = launchArt(a);
      another.current = () => {
        cur = pickArt(cur, Math.random());
        const icon = credit.current?.querySelector("button svg") as SVGElement | null;
        if (icon && !still()) {
          spin += 360;
          icon.style.transition = `transform 500ms ${ease()}`;
          icon.style.transform = `rotate(${spin}deg)`;
        }
        if (a.mode === "fixed") void setSetting("ui.home_art", String(cur)).catch(fails("Could not keep this painting"));
        else keepArt(cur);
        void show(cur).catch(fails("Could not load the painting"));
      };
      await show(cur);
    })().catch(() => {});
    let t = 0;
    const later = () => { clearTimeout(t); t = window.setTimeout(run, 150); };
    const ro = new ResizeObserver(later);
    ro.observe(cv);
    const mo = new MutationObserver(() => { requestAnimationFrame(run); window.setTimeout(run, 400); });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-mode", "data-accent"] });
    const onVis = (e: Event) => { vis = (e as CustomEvent<number>).detail / 100; run(); };
    addEventListener(HOME_VIS_EVENT, onVis);
    return () => { alive = false; seq++; ro.disconnect(); mo.disconnect(); clearTimeout(t); removeEventListener(HOME_VIS_EVENT, onVis); };
  }, []);
  useEffect(() => {
    const h = text.current;
    if (!h || n < 0) return;
    const s = document.createElement("span");
    s.textContent = artCredit(n);
    h.append(s);
    if (h.children.length > 1) swap(h, s);
  }, [n]);
  return (
    <>
      <div class="ns-art" aria-hidden="true"><canvas ref={ref} class="ns-layer" /></div>
      {n >= 0 && (
        <p class="ns-credit" ref={credit}>
          <IconButton size="sm" variant="ghost" label="Show another painting" title="Show another painting" onClick={() => another.current()} icon={<G n="refresh" />} />
          <span class="ns-text" ref={text} aria-live="polite" />
        </p>
      )}
    </>
  );
}
