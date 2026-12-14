import { useEffect, useRef } from "preact/hooks";
import { loadSettings } from "../../lib/actions";
import { HOME_VIS_EVENT, homeArtOf } from "../../lib/homeart";
import "./homebg.css";

// The Home background where no painting shows (a browser, or the desktop app with ui.home_art
// off): contour lines of a slow noise, drawn as the paintings are, in ordered (Bayer) dots of the
// theme's ink with a few crests in its accent. No image: the field is computed in a canvas after
// first paint, new on each load, and thins out toward the middle, where the panel stands. This
// module is imported on idle, so it never counts against the first-load budget.

const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map((v) => (v + 0.5) / 16);
const SEED = Math.random() * 1000;

const hash = (x: number, y: number) => {
  const s = Math.sin(x * 127.1 + y * 311.7 + SEED) * 43758.5453;
  return s - Math.floor(s);
};
// Smooth value noise, three octaves.
function noise(x: number, y: number) {
  const xi = Math.floor(x),
    yi = Math.floor(y);
  let fx = x - xi,
    fy = y - yi;
  fx = fx * fx * (3 - 2 * fx);
  fy = fy * fy * (3 - 2 * fy);
  const a = hash(xi, yi),
    b = hash(xi + 1, yi),
    c = hash(xi, yi + 1),
    d = hash(xi + 1, yi + 1);
  return a + (b - a) * fx + (c - a) * fy + (a - b - c + d) * fx * fy;
}
const fbm = (x: number, y: number) => 0.6 * noise(x, y) + 0.3 * noise(x * 2.1, y * 2.1) + 0.1 * noise(x * 4.3, y * 4.3);

// Any CSS colour (hex, rgb, oklch) to 0..255 RGB.
function rgbOf(c: string): [number, number, number] {
  const x = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
  x.fillStyle = c;
  x.fillRect(0, 0, 1, 1);
  const d = x.getImageData(0, 0, 1, 1).data;
  return [d[0], d[1], d[2]];
}

// fieldAt is the dot density (0..1) at u,v in 0..1 for a view of aspect a, and whether the point
// is a crest (drawn in the accent). Bands of the noise make the contour lines.
export function fieldAt(u: number, v: number, a: number): [number, boolean] {
  const n = fbm(u * a * 2.2, v * 2.2);
  const band = 0.5 + 0.5 * Math.sin(n * 44);
  const edge = Math.min(1, Math.max(0, Math.hypot((u - 0.5) * 1.25, v - 0.5) * 2.4 - 0.35));
  return [(0.02 + 0.4 * band ** 3) * edge, band > 0.9 && n > 0.66];
}

export function drawField(cv: HTMLCanvasElement, vis: number) {
  const r = cv.getBoundingClientRect();
  if (!r.width || !r.height) return;
  const dpr = Math.min(2, devicePixelRatio || 1);
  const W = (cv.width = Math.round(r.width * dpr)),
    H = (cv.height = Math.round(r.height * dpr));
  const ctx = cv.getContext("2d")!;
  const cs = getComputedStyle(cv);
  const ink = rgbOf(cs.getPropertyValue("--t-text").trim() || "#888");
  const ember = rgbOf(cs.getPropertyValue("--t-ember").trim() || "#c2410c");
  const cell = 2.5,
    ds = Math.round(2 * dpr);
  const gw = Math.ceil(r.width / cell),
    gh = Math.ceil(r.height / cell),
    a = r.width / r.height;
  const out = ctx.createImageData(W, H),
    o = out.data;
  // Visibility 0 is a whisper, 60 the default look, 100 the densest.
  const k = 0.3 + vis,
    ia = Math.round(255 * (0.06 + 0.3 * vis)),
    ea = Math.round(255 * (0.15 + 0.6 * vis));
  for (let y = 0; y < gh; y++) {
    for (let x = 0; x < gw; x++) {
      const [p, hot] = fieldAt(x / gw, y / gh, a);
      if (BAYER[(y & 3) * 4 + (x & 3)] > p * k) continue;
      const t = hot ? ember : ink,
        al = hot ? ea : ia;
      const px = Math.round(x * cell * dpr),
        py = Math.round(y * cell * dpr);
      for (let yy = py; yy < Math.min(H, py + ds); yy++) {
        for (let xx = px; xx < Math.min(W, px + ds); xx++) {
          const j = (yy * W + xx) * 4;
          o[j] = t[0];
          o[j + 1] = t[1];
          o[j + 2] = t[2];
          o[j + 3] = al;
        }
      }
    }
  }
  ctx.putImageData(out, 0, 0);
  cv.dataset.gen = "";
}

export function HomeField() {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const cv = ref.current;
    if (!cv) return;
    let vis = -1,
      alive = true,
      t = 0;
    const run = () => alive && vis >= 0 && drawField(cv, vis);
    void loadSettings()
      .catch(() => null)
      .then((s) => {
        vis = homeArtOf(s).vis / 100;
        run();
      });
    const ro = new ResizeObserver(() => {
      clearTimeout(t);
      t = window.setTimeout(run, 150);
    });
    ro.observe(cv);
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
      ro.disconnect();
      mo.disconnect();
      clearTimeout(t);
      removeEventListener(HOME_VIS_EVENT, onVis);
    };
  }, []);
  return <canvas ref={ref} class="ns-bg" aria-hidden="true" />;
}
