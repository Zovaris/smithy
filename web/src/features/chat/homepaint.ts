// The Home painting as a stipple: the drawing homebg puts in its canvas, kept apart from the
// component so its tone mapping can be tested and rendered on its own. Dark mode lays light on a
// dark sheet: a dot where the painting is bright, in its colour lifted toward the theme's ink.
// Light mode is a fine-grained print on the paper (printLight). Each painting gets its own
// tone curve, so a busy or dark one covers about as much of the view as a calm one instead of
// turning into an even mesh, and the dots thin out toward the middle, where the panel stands.

const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map((v) => (v + 0.5) / 16);

// How much of the view a painting's dots cover at visibility 60, before the middle thins out.
export const COVER = { dark: 0.26, light: 0.4 };

// boxBlur is a separable box blur of a w x h grid with radius r, run twice (close to a gaussian).
function boxBlur(a: Float32Array, w: number, h: number, r: number): Float32Array {
  const pass = (src: Float32Array, n: number, len: number, at: (line: number, k: number) => number) => {
    const dst = new Float32Array(src.length);
    for (let line = 0; line < n; line++) {
      const get = (k: number) => src[at(line, Math.min(len - 1, Math.max(0, k)))];
      let s = 0;
      for (let k = -r; k <= r; k++) s += get(k);
      for (let k = 0; k < len; k++) {
        dst[at(line, k)] = s / (2 * r + 1);
        s += get(k + r + 1) - get(k - r);
      }
    }
    return dst;
  };
  let b = a;
  for (let i = 0; i < 2; i++) b = pass(pass(b, h, w, (y, x) => y * w + x), w, h, (x, y) => y * w + x);
  return b;
}

// toneOf maps a painting's luminance grid (0..1, after auto levels) to dot density (0..1) for a
// mode: local tone mapping first (each value against its blurred surround, so a large dark mass
// keeps its shapes instead of filling solid), then the curve that brings the mean to the mode's cover. The same painting in light and dark covers about the same share of the view.
export function toneOf(lum: Float32Array, w: number, h: number, dark: boolean): Float32Array {
  const base = boxBlur(lum, w, h, Math.max(2, Math.round(Math.min(w, h) / 14)));
  const s = new Float32Array(lum.length);
  // Base and detail: the broad light of the painting is flattened (hard on paper, where a dark
  // mass would ink solid), its edges and modelling kept at more than full strength.
  const keep = dark ? 0.85 : 0.6, gain = dark ? 0.8 : 1.6;
  for (let i = 0; i < s.length; i++) {
    const l = Math.min(1, Math.max(0, 0.5 + (base[i] - 0.5) * keep + (lum[i] - base[i]) * (1 + gain)));
    s[i] = dark ? l : 1 - l;
  }
  const target = dark ? COVER.dark : COVER.light;
  const step = Math.max(1, Math.floor(s.length / 4000));
  // Dark: a power curve. Light: a knee, so flat midtones drop to bare paper and only the darker
  // shapes take ink (a power curve there leaves an even grey mesh over a night scene).
  const curve = dark ? (v: number, g: number) => Math.pow(v, g) : (v: number, t: number) => Math.pow(Math.max(0, (v - t) / (1 - t)), 1.2);
  const mean = (g: number) => { let m = 0, n = 0; for (let i = 0; i < s.length; i += step) { m += curve(s[i], g); n++; } return m / n; };
  let lo = dark ? 0.4 : 0, hi = dark ? 6 : 0.95;
  for (let k = 0; k < 16; k++) { const g = (lo + hi) / 2; if (mean(g) > target) lo = g; else hi = g; }
  const g = (lo + hi) / 2;
  for (let i = 0; i < s.length; i++) s[i] = curve(s[i], g);
  return s;
}

// calmAt is how much of the painting shows at u,v in 0..1 (view aspect a): all of it at the edges,
// a third under the panel in the middle.
export function calmAt(u: number, v: number, a: number): number {
  const d = Math.hypot((u - 0.5) * Math.min(1.6, a) * 0.9, v - 0.5);
  const e = Math.min(1, Math.max(0, (d - 0.18) / 0.32));
  return 0.35 + 0.65 * e * e * (3 - 2 * e);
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
function sample(img: CanvasImageSource & { width: number; height: number }, w: number, h: number, anchorY = 0.5) {
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const x = c.getContext("2d", { willReadFrequently: true })!;
  const s = Math.max(w / img.width, h / img.height);
  const dw = img.width * s, dh = img.height * s;
  x.drawImage(img, (w - dw) / 2, (h - dh) * anchorY, dw, dh);
  const d = x.getImageData(0, 0, w, h).data;
  const lum = new Float32Array(w * h);
  for (let i = 0; i < lum.length; i++) lum[i] = (0.2126 * d[i * 4] + 0.7152 * d[i * 4 + 1] + 0.0722 * d[i * 4 + 2]) / 255;
  const sorted = Float32Array.from(lum).sort();
  const lo = sorted[Math.floor(sorted.length * 0.02)], hi = sorted[Math.floor(sorted.length * 0.995)];
  for (let i = 0; i < lum.length; i++) lum[i] = Math.min(1, Math.max(0, (lum[i] - lo) / (hi - lo || 1)));
  return { rgb: d, lum };
}

export const isDark = () => document.documentElement.dataset.mode === "dark" || (!document.documentElement.dataset.mode && matchMedia("(prefers-color-scheme: dark)").matches);

// Where each painting is cut when the view is wider than it (0 top, 1 bottom): only the ones
// whose subject sits off the middle.
const ANCHOR: Record<number, number> = { 0: 0.98 };

// How much of the view light mode inks at visibility 60, before grain: a light theme first.
export const PRINT_COVER = 0.26;

// printLight is light mode for every painting: a fine-grained print on the paper. Log exposure
// opens the shadows; each value set against its surround keeps faces and masonry modelled while
// broad dark areas dissolve into the paper; a per-painting curve brings the ink to PRINT_COVER, so
// a night scene stays light and a daytime one still prints. Ink runs from charcoal to ochre with
// the painting's warmth, and a fire (bright and warm) prints as a light ochre fleck, not bare paper.
function printLight(ctx: CanvasRenderingContext2D, img: CanvasImageSource & { width: number; height: number }, vis: number, dpr: number, art: number) {
  const { width, height } = ctx.canvas;
  const w = Math.max(1, Math.round(width / dpr));
  const h = Math.max(1, Math.round(height / dpr));
  const { rgb, lum } = sample(img, w, h, ANCHOR[art] ?? 0.5);
  for (let i = 0; i < lum.length; i++) lum[i] = Math.log1p(8 * lum[i]) / Math.log(9);
  const surround = boxBlur(lum, w, h, Math.max(2, Math.round(w / 35)));
  const clamp = (n: number) => Math.min(1, Math.max(0, n));
  const ink = new Float32Array(lum.length), warm = new Float32Array(lum.length), fire = new Float32Array(lum.length);
  for (let i = 0; i < lum.length; i++) {
    const l = lum[i];
    warm[i] = clamp((rgb[i * 4] - rgb[i * 4 + 2]) / 135) * (1 - 0.45 * l);
    ink[i] = clamp(0.78 * (1 - l) + 0.72 * (surround[i] - l) + 0.25 * warm[i]);
    fire[i] = clamp((l - 0.6) / 0.3) * clamp((rgb[i * 4] - rgb[i * 4 + 2] - 40) / 100);
  }
  // A knee first, so flat midtones drop to bare paper instead of a grey veil; a pale painting
  // that cannot reach the cover even with no knee is lifted with a power curve instead.
  const step = Math.max(1, Math.floor(ink.length / 4000));
  const curve = (v: number, t: number, g: number) => Math.pow(Math.max(0, (v - t) / (1 - t)), g);
  const mean = (t: number, g: number) => { let m = 0, n = 0; for (let i = 0; i < ink.length; i += step) { m += curve(ink[i], t, g); n++; } return m / n; };
  const solve = (lo: number, hi: number, f: (x: number) => number) => { for (let k = 0; k < 16; k++) { const x = (lo + hi) / 2; if (f(x) > PRINT_COVER) lo = x; else hi = x; } return (lo + hi) / 2; };
  const knee = mean(0, 1.6) > PRINT_COVER;
  const t = knee ? solve(0, 0.95, (x) => mean(x, 1.6)) : 0;
  const g = knee ? 1.6 : solve(0.2, 1.6, (x) => mean(0, x));
  const plate = ctx.createImageData(width, height);
  const a = 255 * Math.min(1, 0.1 + 1.15 * vis);
  let seed = 37;
  for (let y = 0; y < plate.height; y++) {
    const v = (y + 0.5) / plate.height;
    for (let x = 0; x < plate.width; x++) {
      const u = (x + 0.5) / plate.width;
      const i = Math.floor(v * h) * w + Math.floor(u * w);
      const f = 0.4 * fire[i], q = curve(ink[i], t, g), p = Math.max(q, f), c = f > q ? 1 : warm[i];
      seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
      const j = (y * plate.width + x) * 4;
      plate.data[j] = 30 + 191 * c;
      plate.data[j + 1] = 44 + 88 * c;
      plate.data[j + 2] = 54 - 34 * c;
      plate.data[j + 3] = a * (0.69 * p + (seed / 4294967296 < p ? 0.31 : 0));
    }
  }
  ctx.putImageData(plate, 0, 0);
}

// paint draws img into cv as the stipple at visibility vis (0..1): 0 a whisper, 0.6 the default
// look, 1 the full painting.
export function paint(cv: HTMLCanvasElement, img: CanvasImageSource & { width: number; height: number }, vis: number, art?: number) {
  const dark = isDark();
  cv.dataset.art = dark ? "dark" : "light";
  const r = cv.getBoundingClientRect();
  if (!r.width || !r.height) return;
  const dpr = Math.min(2, devicePixelRatio || 1);
  const W = (cv.width = Math.round(r.width * dpr)), H = (cv.height = Math.round(r.height * dpr));
  const ctx = cv.getContext("2d")!;
  if (!dark) {
    printLight(ctx, img, vis, dpr, art ?? -1);
    cv.dataset.ready = "";
    return;
  }
  const cs = getComputedStyle(cv);
  const ink = rgbOf(cs.getPropertyValue("--t-text").trim() || "#888");
  const ember = rgbOf(cs.getPropertyValue("--t-ember").trim() || "#c2410c");

  const cell = 2.5, ds = Math.round((dark ? 2 : 2.25) * dpr); // css px; light dots a touch larger, ink on paper reads thinner than light on dark
  const gw = Math.ceil(r.width / cell), gh = Math.ceil(r.height / cell), a = r.width / r.height;
  const { rgb, lum } = sample(img, gw, gh);
  const tone = toneOf(lum, gw, gh, dark);
  const out = ctx.createImageData(W, H);
  const o = out.data;
  const k = 0.4 + vis;
  // Light: ink dots are nearly opaque but pressed toward the theme's ink, so they read as pigment
  // on paper rather than a grey veil. Dark: dots glow at a softer opacity. Light covers more of the view, darker, so it reads as strongly as dark.
  const alpha = Math.round(255 * Math.min(1, dark ? 0.12 + 1.1 * vis : 0.5 + 0.9 * vis));
  const tint = dark ? 0.22 : 0.15;

  for (let y = 0; y < gh; y++) {
    for (let x = 0; x < gw; x++) {
      const i = y * gw + x;
      const l = lum[i];
      let R = rgb[i * 4], G = rgb[i * 4 + 1], B = rgb[i * 4 + 2];
      const hot = l > 0.8 && R > G * 1.15 && R > B * 1.3;
      const calm = calmAt(x / gw, y / gh, a);
      // The fire: dense accent dots on dark; on paper it stays paper, flecked with the accent.
      let p = hot ? (dark ? 0.85 : 0.3) : tone[i];
      p *= k * calm;
      if (BAYER[(y & 3) * 4 + (x & 3)] > p) continue;
      const t = hot ? ember : ink;
      const m = (R + G + B) / 3, sat = dark ? 1.5 : 1.6;
      R = m + (R - m) * sat; G = m + (G - m) * sat; B = m + (B - m) * sat;
      // Light: every dot brought to the same dark ink value, so a brown shadow and a red cloak
      // print as pigment, not as one grey.
      const g = hot ? 1 : dark ? 1.25 + 0.35 * (1 - l) : 48 / Math.max(20, m);
      const kk = hot ? 0.5 : tint;
      R = Math.min(255, Math.max(0, R * g * (1 - kk) + t[0] * kk));
      G = Math.min(255, Math.max(0, G * g * (1 - kk) + t[1] * kk));
      B = Math.min(255, Math.max(0, B * g * (1 - kk) + t[2] * kk));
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
