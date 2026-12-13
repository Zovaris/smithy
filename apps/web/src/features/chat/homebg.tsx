import { useEffect, useRef, useState } from "preact/hooks";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { G } from "../../components/glyphs";
import { loadSettings, setSetting } from "../../lib/actions";
import { fails } from "../../lib/notify";
import "./homebg.css";
import { ART_COUNT, artBytes, artCredit, type HomeArt, HOME_VIS_EVENT, homeArtOf, pickArt } from "../../lib/homeart";
import { drawField } from "./homefield";
import { paint } from "./homepaint";

// The Home background (desktop app only): a public-domain painting re-drawn as a dense colour
// stipple in a canvas after first paint. This module is imported on idle and only inside the
// desktop shell, so it never counts against the first-load budget, and the paintings come from the
// shell's bundle resources (home_art command), never the web build; homepaint draws it (light on
// a dark sheet, ink on a light one). It fills the whole
// view; the new-session panel is the one solid thing on it (homebg.css). With ui.home_art off it
// draws the generated field a browser gets (homefield).

type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;
const invoke = (): Invoke | undefined =>
  (window as { __TAURI__?: { core?: { invoke?: Invoke } } }).__TAURI__?.core?.invoke;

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
  } catch {
    /* no storage: the painting lasts as long as the page */
  }
}

// The bytes are decoded straight from memory (no blob: URL), so no img-src rule is in the way.
// They arrive as an ArrayBuffer over Tauri's ipc: fetch, and as a plain number array when the
// page's CSP blocks that fetch and Tauri falls back to postMessage (the app build's case on macOS).
async function loadArt(n: number): Promise<ImageBitmap> {
  const call = invoke();
  if (!call) throw new Error("no desktop shell");
  return createImageBitmap(new Blob([artBytes(await call("home_art", { n }))], { type: "image/jpeg" }));
}

const still = () =>
  matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.hasAttribute("data-still");
const ease = () =>
  getComputedStyle(document.documentElement).getPropertyValue("--sph-ease-emphasis").trim() || "ease-out";

// swap crossfades host's other children out (from wherever they are, so a click mid-fade never
// jumps) while `next`, already appended, fades in: opacity only, 450ms, 120ms under reduced motion.
// It steps inline opacity each frame rather than leaning on a CSS transition or the Web Animations
// API: in the app's WebView a canvas drawn in the same task it was appended showed at once. A new
// swap on the same host takes over the running one, so rapid clicks never stack fades.
const fading = new WeakMap<HTMLElement, number>();
function swap(host: HTMLElement, next: HTMLElement) {
  cancelAnimationFrame(fading.get(host) ?? 0);
  const duration = still() ? 120 : 450;
  const olds = (Array.from(host.children) as HTMLElement[])
    .filter((o) => o !== next)
    .map((o) => {
      o.setAttribute("aria-hidden", "true");
      o.style.transition = "none";
      return { o, from: Number(getComputedStyle(o).opacity) };
    });
  next.style.transition = "none";
  next.style.opacity = "0";
  let t0 = -1;
  const step = (now: number) => {
    if (t0 < 0) t0 = now;
    const t = Math.min(1, (now - t0) / duration),
      e = t < 0.5 ? 2 * t * t : 1 - (2 - 2 * t) ** 2 / 2;
    next.style.opacity = String(e);
    for (const { o, from } of olds) o.style.opacity = String(from * (1 - e));
    if (t < 1) return void fading.set(host, requestAnimationFrame(step));
    for (const { o } of olds) o.remove();
    fading.delete(host);
  };
  fading.set(host, requestAnimationFrame(step));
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
    let art = -1;
    let img: ImageBitmap | null = null;
    let vis = 0;
    let alive = true;
    let off = false;
    // Off: no painting, the generated field (homefield) instead.
    const run = () => alive && (off ? drawField(layer, vis) : img && paint(layer, img, vis, art));
    const show = async (k: number) => {
      const mine = ++seq;
      const next = await loadArt(k);
      if (!alive || mine !== seq) return;
      img = next;
      art = k;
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
        if (a.mode === "fixed")
          void setSetting("ui.home_art", String(cur)).catch(fails("Could not keep this painting"));
        else keepArt(cur);
        void show(cur).catch(fails("Could not load the painting"));
      };
      await show(cur);
    })().catch(() => {});
    let t = 0;
    const later = () => {
      clearTimeout(t);
      t = window.setTimeout(run, 150);
    };
    const ro = new ResizeObserver(later);
    ro.observe(cv.parentElement!);
    const mo = new MutationObserver(() => {
      requestAnimationFrame(run);
      window.setTimeout(run, 400);
    });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-mode", "data-accent"] });
    const onVis = (e: Event) => {
      vis = (e as CustomEvent<number>).detail / 100;
      run();
    };
    addEventListener(HOME_VIS_EVENT, onVis);
    return () => {
      alive = false;
      seq++;
      ro.disconnect();
      mo.disconnect();
      clearTimeout(t);
      removeEventListener(HOME_VIS_EVENT, onVis);
    };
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
      <div class="ns-art" aria-hidden="true">
        <canvas ref={ref} class="ns-layer" />
      </div>
      {n >= 0 && (
        <p class="ns-credit" ref={credit}>
          <IconButton
            size="sm"
            variant="ghost"
            label="Show another painting"
            title="Show another painting"
            onClick={() => another.current()}
            icon={<G n="refresh" />}
          />
          <span class="ns-text" ref={text} aria-live="polite" />
        </p>
      )}
    </>
  );
}
