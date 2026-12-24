// A bot's face, put together from parts: Bloom's (MIT, @winkfold/avatars) and ours, picked by its name.
export type Parts = { shape: string; color: string; hair: string; eyes: string; mouth: string; extra: string };
export type Mood = "glad" | "off";
type Eyes = [string, string, string?, number?];
const s = (d: string, w = 5.4) => `<path d="${d}" fill="none" stroke="currentColor" stroke-width="${w}"/>`,
  f = (d: string) => `<path d="${d}"/>`,
  e = (x: number, y: number, a: number, b: number, r = 0) =>
    `<ellipse cx="${x}" cy="${y}" rx="${a}" ry="${b}" transform="rotate(${r} ${x} ${y})"/>`;
const flower = (n: number, R: number, r: number) => {
  let d = "";
  for (let i = 0; i <= n; i++) {
    const a = (i / n) * 2 * Math.PI - Math.PI / 2,
      m = ((i - 0.5) / n) * 2 * Math.PI - Math.PI / 2,
      p = [64 + r * Math.cos(a - Math.PI / n), 64 + r * Math.sin(a - Math.PI / n)];
    if (!i) {
      d = `M${p.map((x) => x.toFixed(1)).join(" ")}`;
      continue;
    }
    const q = [64 + r * Math.cos(a - Math.PI / n), 64 + r * Math.sin(a - Math.PI / n)],
      c = ((Math.PI * r) / n) * 0.98;
    void m;
    d += `A${c.toFixed(1)} ${c.toFixed(1)} 0 0 1 ${q.map((x) => x.toFixed(1)).join(" ")}`;
  }
  return d + "Z";
};
// each: [silhouette, y of its top]
const polar = (R: number, k: number, n: number, turn = 0) => {
  let d = "";
  for (let i = 0; i < 180; i++) {
    const a = (i / 180) * 2 * Math.PI,
      r = R + k * Math.cos(n * (a - turn));
    d += (i ? "L" : "M") + (64 + r * Math.sin(a)).toFixed(1) + " " + (64 - r * Math.cos(a)).toFixed(1);
  }
  return `<path d="${d}Z"/>`;
};
// a polygon with round corners
const soft = (pts: number[][], r: number) => {
  const n = pts.length,
    at = (p: number[], q: number[]) => {
      const d = Math.hypot(q[0] - p[0], q[1] - p[1]),
        k = Math.min(r, d / 2) / d;
      return [p[0] + (q[0] - p[0]) * k, p[1] + (q[1] - p[1]) * k].map((x) => x.toFixed(1)).join(" ");
    };
  return `<path d="${pts.map((p, i) => `${i ? "L" : "M"}${at(p, pts[(i + n - 1) % n])}Q${p.join(" ")} ${at(p, pts[(i + 1) % n])}`).join("")}Z"/>`;
};
export const SHAPES: Record<string, [string, number]> = {
  cloud: [
    '<circle cx="64" cy="49" r="38"/><circle cx="36" cy="72" r="28"/><circle cx="93" cy="71" r="27"/><rect x="12" y="60" width="104" height="50" rx="25"/>',
    11,
  ],
  diamond: ['<rect x="19" y="19" width="90" height="90" rx="26" transform="rotate(45 64 64)"/>', 11],
  star: [polar(48, 9, 5), 7],
  cookie: [polar(51, 3.4, 12), 10],
  tri: [polar(48, 8, 3), 8],
  egg: ['<path d="M64 8c26 0 43 34 43 62 0 30-18 49-43 49S21 100 21 70C21 42 38 8 64 8Z"/>', 8],
  arch: ['<path d="M64 8c28 0 46 20 46 48v44c0 11-7 18-18 18H36c-11 0-18-7-18-18V56C18 28 36 8 64 8Z"/>', 8],
  shield: [
    '<path d="M36 13c18-7 38-7 56 0 11 4 17 11 17 23v24c0 28-18 47-45 57C37 107 19 88 19 60V36c0-12 6-19 17-23Z"/>',
    9,
  ],
  octagon: [
    '<path d="M45 11h38c6 0 11 2 15 6l13 13c4 4 6 9 6 15v38c0 6-2 11-6 15l-13 13c-4 4-9 6-15 6H45c-6 0-11-2-15-6L17 98c-4-4-6-9-6-15V45c0-6 2-11 6-15l13-13c4-4 9-6 15-6Z"/>',
    10,
  ],
  leaf: ['<path d="M26 12h46c26 0 44 19 44 45v45c0 9-5 14-14 14H57c-26 0-45-18-45-44V26c0-9 5-14 14-14Z"/>', 12],
  capsule: ['<rect x="24" y="6" width="80" height="116" rx="40" transform="rotate(38 64 64)"/>', 16],
  burst: [polar(49, 6, 8), 9],
  round: ['<circle cx="64" cy="64" r="54"/>', 10],
  pebble: [
    '<path d="M112 44c10 18 9 44-8 60-14 14-40 16-63 9C21 106 9 92 10 71c1-24 19-41 40-52 25-12 48-4 62 25Z"/>',
    12,
  ],
  square: ['<path d="M64 10c39 0 54 14 54 54s-15 54-54 54S10 104 10 64 25 10 64 10Z"/>', 10],
  tall: ['<rect x="22" y="8" width="84" height="112" rx="31"/>', 8],
  wide: ['<path d="M39 23h51c21 0 31 16 31 41s-12 42-33 42H41c-22 0-34-16-34-41s11-42 32-42Z"/>', 23],
  flower: [`<path d="${flower(8, 0, 48)}"/>`, 9],
  clover: [`<path d="${flower(5, 0, 43)}"/>`, 11],
  ghost: [
    '<path d="M64 9c31 0 47 21 47 50v52c0 8-8 9-13 4-5-5-11-5-16 0-5 5-12 5-18 0-6 5-13 5-18 0-5-5-11-5-16 0-5 5-13 4-13-4V59C17 30 33 9 64 9Z"/>',
    9,
  ],
  drop: [
    '<path d="M70 9c5 0 8 3 11 8 14 20 34 32 34 58 0 27-22 44-51 44S13 102 13 75c0-29 24-40 43-60 4-4 9-6 14-6Z"/>',
    14,
  ],
  hex: [
    '<path d="M50 13c9-5 19-5 28 0l26 15c9 5 14 13 14 23v26c0 10-5 18-14 23l-26 15c-9 5-19 5-28 0l-26-15c-9-5-14-13-14-23V51c0-10 5-18 14-23Z"/>',
    10,
  ],
  pentagon: [
    soft(
      [
        [64, 6],
        [122, 50],
        [100, 118],
        [28, 118],
        [6, 50],
      ],
      26,
    ),
    14,
  ],
  gem: [
    soft(
      [
        [36, 14],
        [92, 14],
        [120, 52],
        [64, 122],
        [8, 52],
      ],
      20,
    ),
    14,
  ],
  plus: [
    soft(
      [
        [40, 9],
        [88, 9],
        [88, 40],
        [119, 40],
        [119, 88],
        [88, 88],
        [88, 119],
        [40, 119],
        [40, 88],
        [9, 88],
        [9, 40],
        [40, 40],
      ],
      15,
    ),
    9,
  ],
  dome: ['<path d="M64 14c32 0 53 23 53 55v24c0 10-6 16-16 16H27c-10 0-16-6-16-16V69c0-32 21-55 53-55Z"/>', 14],
  barrel: [
    '<path d="M34 12h60c9 0 14 4 16 13 6 26 6 52 0 78-2 9-7 13-16 13H34c-9 0-14-4-16-13-6-26-6-52 0-78 2-9 7-13 16-13Z"/>',
    12,
  ],
  petals: [`<path d="${flower(4, 0, 38)}"/>`, 12],
  puff: [polar(50, 4, 6), 9],
  bean: ['<path d="M35 14c21-9 36 5 52 8 21 4 32 21 30 43-2 27-20 51-49 53-33 3-59-18-58-51C11 42 17 22 35 14Z"/>', 12],
};
const wash = (bg: string, a: string, b: string, c: string, d: string): [string, string] => [
  bg,
  `42 34 60 ${a}|86 82 66 ${b}|34 98 56 ${c}|100 34 44 ${d}`,
];
export const COLORS: Record<string, [string, string]> = {
  mango: wash("#FFE9C2", "#FFD166", "#FF8C42", "#F25F5C", "#FFF1A8"),
  berry: wash("#F2D4E4", "#F9A1C2", "#B5338A", "#6A3FC4", "#FFC9B9"),
  jade: wash("#D2F0DC", "#A6F0B8", "#14A37F", "#1C7C94", "#E4F7A1"),
  cobalt: wash("#D3DEFA", "#9DB9FF", "#2F5BEA", "#7A3FE0", "#A8ECFF"),
  sand: wash("#F4E9D8", "#F0D3A8", "#D49A6A", "#A8785C", "#FFF0CC"),
  silver: wash("#E8E9EE", "#D7DAE6", "#9AA1B8", "#7C86B8", "#FBE3D6"),
  aqua: wash("#D2F4F4", "#9FF5E5", "#22B8CF", "#4C6EF5", "#D8FFC9"),
  melon: wash("#FCE2D4", "#FFB59E", "#FF6B6B", "#51CF9A", "#FFE99A"),
  peach: ["#FADBD6", "80 31 63 #FFB77C|33 90 62 #8D90E8|78 80 53 #F35579|86 62 39 #F67768"],
  lilac: ["#E2E3F2", "78 28 61 #BADDAB|34 75 66 #8FADE9|88 95 59 #9E76E8|27 91 35 #8BCED7"],
  meadow: ["#E3EDC9", "40 40 58 #EDD979|86 64 73 #82CA9D|37 96 61 #52BDA8|109 31 49 #DCF592"],
  sky: ["#D3ECF3", "42 31 59 #AAE6E8|90 89 65 #598DEA|92 38 58 #7BCBF1|26 70 41 #E2F2D2"],
  noon: ["#F8E4C2", "39 39 62 #F89B75|85 68 62 #FFD24F|29 101 59 #A8D8BA"],
  orchid: ["#F3D9E8", "49 31 66 #FEA0B4|69 76 60 #D48BF1|88 107 55 #9475DF|31 96 47 #F8BDCB"],
  mint: ["#D5EEE5", "36 39 58 #C1E9BB|62 81 64 #43C9BD|91 56 47 #879FEA|23 92 49 #9DDCDD"],
  candy: ["#F5DBD7", "29 35 62 #E5B7EC|71 55 66 #F16A9C|92 92 60 #FC9A67|57 112 60 #F9C896"],
  ember: ["#FFE0C7", "38 34 60 #FFC26B|88 74 66 #FF7A3D|40 98 58 #F2545B|100 30 44 #FFE08A"],
  iris: ["#DEDCF7", "40 36 62 #A9B4FF|86 84 66 #6A5BE2|34 96 54 #C49BF5|96 32 46 #8FD0FF"],
  lemon: ["#F7F3C6", "44 36 62 #FFF07A|88 80 64 #F6C343|34 98 56 #C7E06B|100 36 44 #FFF6B0"],
  brick: ["#F6D6CC", "42 34 60 #FFAE96|84 82 66 #D9483B|32 96 54 #8C6BD6|98 34 44 #FFCFA3"],
  lagoon: ["#CDEBEA", "42 34 60 #8CF0D3|86 82 66 #1E9FB5|34 98 56 #3B7BE0|100 34 44 #C8F5C2"],
  moss: ["#E0E8CF", "42 34 60 #CFE58B|86 82 66 #5E9E52|34 98 56 #2F8F7E|100 34 44 #F1E58A"],
  cherry: wash("#FAD0CC", "#FF8F7E", "#E3172F", "#B5174B", "#FFC0A0"),
  grape: wash("#E6D8F6", "#D3A6FF", "#7B35D8", "#A93BC9", "#B9C4FF"),
  copper: wash("#F3DCCB", "#F7B58A", "#B8582E", "#8E4A6A", "#FFD9A0"),
  lime: wash("#EAF6C8", "#DDF76B", "#7CC52B", "#2FA873", "#FFF59A"),
  fjord: wash("#CFE3EC", "#8FD3E8", "#1F6F9F", "#2C4FA3", "#B9F0DC"),
  slate: wash("#DDE1E8", "#C2CBDA", "#66758F", "#4F6A7E", "#E9D9CF"),
  rose: ["#FADCE3", "42 34 60 #FFC0CB|86 82 66 #F0608A|34 98 56 #FF9E7A|100 34 44 #FFE1C4"],
  dusk: ["#DCDDF0", "42 34 60 #F7A8B8|86 82 66 #5566C9|34 98 56 #3E8FC4|100 34 44 #FFD2A8"],
};
export const HAIR: Record<string, string> = {
  none: "",
  crown: f("M44 30V13l10 8 10-12 10 12 10-8v17Z"),
  swirl: s("M64 34c-13 0-15-19-1-20 10-.6 13 11 5 13.500-5 1.500-8-3-5.500-6", 4.8),
  band: s("M22 34q42-14 84 0", 6),
  mohawk: f("M57 2h14l3 24q-10 6-20 0Z"),
  sweep: f("M27 15c7 5 16 7 25 7 8 0 14-3 19-8 2.6-2.7 5.3-2 4.7 1.4-1.6 9.3-11 15.7-22 16.5-13 1-27-4.7-34-11.6Z"),
  twist: f(
    "M69 8c0 6 4 11 9 12 4 1 7-1 9-5 .8-1.7 2.5-2.4 4-1.7 1.5.7 2 2 2 3.9.1 4.7 4 7 9 6.4l2 5c-6.8 2-13-.9-16.1-5.2-3.5 2.6-8.4 3.4-12.8 1.5-7.6-3.2-11.6-10.1-11.6-16.9Z",
  ),
  wave: f(
    "M31 10c4 6 8.4 8.3 13.3 7.4 4.3-.8 7.8-4.8 8.5-12.7l5.6-1.2c0 7.4 2.8 12.2 7.8 11.5 4.7-.7 5.8-4.4 6.7-8.9l5.2 1.5c-1.5 8.3-5.5 13.2-11.8 13.9-5.1.6-8.8-1.6-11.9-5-2.4 3.2-5.6 4.9-9.4 5.3C38 23 31 19 27.5 12.5Z",
  ),
  bowl: s("M42 5c5.5 9.5 12.8 14.1 21.2 14.6C73.8 20.2 82 14.1 87 5", 6.4),
  tuft: f("M63 4c-.5 8.7-6.5 14.6-17.9 18.9-2.4.9-3.1 2.8-1.8 3.7 1.2.9 3.2.6 5.8.1C65 24 72 14.3 72.4 5.9Z"),
  fringe: f(
    "M24 4h80c2 8-2 17-9 21-3-5-6-8-10-10-2 7-7 11-14 13-1-6-3-10-7-13-4 7-10 11-18 12 0-5-1-9-3-12-4 4-9 7-15 8-4-6-6-13-4-19Z",
  ),
  spikes: s("M44 6l4 13M57 5l2 15M71 5l-1 15M84 7l-5 13", 5.6),
  part: s("M63 4c-1 12-10 18-26 19M63 4c2 11 12 17 27 17", 5.8),
  dots: e(46, 19, 4, 4) + e(62, 15, 4, 4) + e(78, 18, 4, 4),
  sprout: s("M64 34V22", 4.6) + f("M64 25c-9 1-15-3-17-11 9-2 16 2 17 11Zm0-1c0-8 6-13 16-12 0 8-6 13-16 12Z"),
};
// [left, right, what does not blink]
const dot = (x: number, y: number, a = 3.2, b = 3.8, r = 0) => e(x, y, a, b, r),
  W = (x: string) => `<g fill="#fff">${x}</g>`;
export const EYES: Record<string, Eyes> = {
  dots: [dot(53, 56, 3.2, 3.8, -7), dot(74, 55, 3.2, 3.8, 7)],
  wide: [dot(54, 55, 3.6, 4.6, 5), dot(74, 54, 3.6, 4.6, 12)],
  wink: [dot(54, 56, 3.25, 3.85, -7), s("M68 56.8q4.8-4.5 9.6-.3")],
  happy: [s("M48 58q4-6 9-.7", 5.2), s("M70 57.6q4.5-5 9 .2", 5.2)],
  sleepy: [s("M47 56q5.3 5.4 11 .2", 5.2), s("M69 56q4.8 4.4 10.6-.8", 5.2)],
  flat: [s("M47.5 57h10", 5.6), s("M69.5 57h10", 5.6)],
  side: [dot(60, 56), dot(80, 56)],
  up: [dot(52, 51), dot(74, 51)],
  glasses: [
    dot(52, 56, 2.8, 3.2),
    dot(76, 56, 2.8, 3.2),
    `<g fill="none" stroke="currentColor" stroke-width="4"><circle cx="51" cy="56" r="10"/><circle cx="77" cy="56" r="10"/><path d="M61 54q3-2.5 6 0"/></g>`,
  ],
  visor: [
    W(dot(54, 55.5, 3, 3.4)),
    W(dot(74, 55.5, 3, 3.4)),
    `<rect x="40" y="46" width="48" height="19" rx="9.5"/>`,
    1,
  ],
  brow: [dot(53, 59, 3.2, 3.6), dot(75, 59, 3.2, 3.6), s("M46 47l10 3M81 46l-10 4", 4.4)],
  shine: [dot(52, 56, 5, 6) + W(dot(53.6, 53.6, 1.7, 1.9)), dot(76, 56, 5, 6) + W(dot(77.6, 53.6, 1.7, 1.9))],
  big: [W(dot(51, 55, 9, 10)) + dot(53, 56, 4, 4.8), W(dot(77, 55, 9, 10)) + dot(79, 56, 4, 4.8)],
  lashes: [dot(53, 57) + s("M46 52l-4-3M50 50l-2-4", 3), dot(75, 57) + s("M82 52l4-3M78 50l2-4", 3)],
  monocle: [
    dot(53, 56),
    dot(77, 56, 2.8, 3.2),
    `<g fill="none" stroke="currentColor" stroke-width="3.6"><circle cx="77" cy="56" r="10"/><path d="M86 61q5 8 2 17"/></g>`,
  ],
};
export const MOUTH: Record<string, string> = {
  teeth: f("M52 69h24c0 9-5 14-12 14s-12-5-12-14Z") + `<path d="M55 69h18v4H55Z" fill="#fff"/>`,
  blep: s("M55 71c5.8 4 13 3.4 18-1.5") + `<path d="M61 75h8v4a4 4 0 0 1-8 0Z" fill="#EE8AAB"/>`,
  kiss: s("M62 69q7 1.500 2 4.500q6 1.500-1 5", 4.4),
  smile: s("M55 72c5.8 4 13 3.4 18-1.5"),
  grin: f(
    "M53 70c4 1 13 0 20-3 1.6-.9 3.2.1 3 2.2-.6 7.1-6.3 12.6-12.1 12.9-5.7.3-11.9-4.2-13-8.6-.6-2 .7-4.2 2.1-3.5Z",
  ),
  tongue:
    f(
      "M54 70c4.2 1.7 11.4 1.8 18-.2 2-.7 3.4.6 2.9 2.8-1.3 6.2-6.8 11-11.3 10.6-4.8-.4-9.7-5.1-10.9-10.6-.5-2-.1-3.1 1.3-2.6Z",
    ) + `<path d="M59 80c2.3-2.8 6.4-3 9.6-1.4-1.6 2.4-5.1 4.1-9.6 1.4Z" fill="#EE8AAB"/>`,
  oh: `<ellipse cx="64" cy="75" rx="6.6" ry="7.4" fill="none" stroke="currentColor" stroke-width="5"/>`,
  small: s("M60 74q4 2.6 8.4.1"),
  pout: s("M57 77q6-6.5 14-3", 5.6),
  smirk: s("M56 73.5c6 3.6 12 2.6 17-3.6"),
  curl: s("M52 71q6 7 12 0q6 7 12 0", 4.8),
  wobble: s("M53 74q3.7-4 7.4 0t7.4 0t7.4 0", 4.6),
  line: s("M57 74h14"),
  fangs:
    s("M53 71c6 4.500 16 4.500 22 0", 5) + `<path d="M57 73l2.600 6 2.800-5ZM71 73l-2.600 6-2.800-5Z" fill="#fff"/>`,
  zip: s("M53 74h22", 4.4) + s("M58 70.500v7M64 70.500v7M70 70.500v7", 3),
};
export const EXTRA: Record<string, string> = {
  none: "",
  blush: `<g fill="#FF5D7A" opacity=".38">${e(43, 68, 6, 4)}${e(85, 67, 6, 4)}</g>`,
  freckles: `<g opacity=".6">${e(43, 66, 1.4, 1.4)}${e(47, 69, 1.4, 1.4)}${e(82, 66, 1.4, 1.4)}${e(86, 69, 1.4, 1.4)}</g>`,
  stripes: `<g opacity=".55">${s("M39 66l7 1M39 71l7-.5M89 66l-7 1M89 71l-7-.5", 2.6)}</g>`,
  patch: `<g transform="rotate(-24 85 68)"><rect x="77" y="64.500" width="16" height="7.500" rx="3.700" fill="#FFF4E6"/><path d="M83 66.500v3.600M87 66.500v3.600" stroke="#C99B77" stroke-width="1.500"/></g>`,
};
/** KEYS is every part by name, for the page where you make a face. */
export const KEYS: Record<keyof Parts, string[]> = {
  shape: Object.keys(SHAPES),
  color: Object.keys(COLORS),
  hair: Object.keys(HAIR),
  eyes: Object.keys(EYES),
  mouth: Object.keys(MOUTH),
  extra: Object.keys(EXTRA),
};
const hash = (t: string) => {
  let h = 2166136261;
  for (const c of t) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  h ^= h >>> 15;
  h = Math.imul(h, 2246822507);
  return (h ^ (h >>> 13)) >>> 0;
};
/** pick is the face a name gives. */
export function pick(name: string): Parts {
  const at = (salt: string, l: string[]) => l[hash(salt + name) % l.length];
  return {
    shape: at("a", KEYS.shape),
    color: at("b", KEYS.color),
    hair: at("c", KEYS.hair),
    eyes: at("d", KEYS.eyes),
    mouth: at(
      "e",
      KEYS.mouth.filter((m) => m !== "pout" && m !== "wobble"),
    ),
    extra: hash("f" + name) % 5 > 1 ? "none" : at("f", KEYS.extra),
  };
}
// The names a bot file could give before faces were made of parts (Bloom's own eight).
const OLD: Record<string, Partial<Parts>> = {
  chuckle: { eyes: "happy", mouth: "teeth" },
  drowsy: { eyes: "sleepy", mouth: "small" },
  giddy: { eyes: "wide", mouth: "grin" },
  oops: { eyes: "wide", mouth: "oh" },
  peeking: { eyes: "side", mouth: "smile" },
  pout: { eyes: "flat", mouth: "pout" },
  smirk: { eyes: "brow", mouth: "smirk" },
  wink: { eyes: "wink", mouth: "smile" },
};
/** faceText is a face as a bot file keeps it: shape-color-hair-eyes-mouth-extra. */
export const faceText = (p: Parts) => [p.shape, p.color, p.hair, p.eyes, p.mouth, p.extra].join("-");
/** parse reads that text; an old name keeps its expression, and a part it does not know comes from the bot's name. */
export function parse(face: string, name: string): Parts {
  const d = pick(name);
  if (OLD[face]) return { ...d, ...OLD[face] };
  const [shape, color, hair, eyes, mouth, extra] = face.split("-");
  const got: Record<string, string | undefined> = { shape, color, hair, eyes, mouth, extra };
  for (const k of Object.keys(d) as (keyof Parts)[]) if (KEYS[k].includes(got[k] ?? "")) d[k] = got[k]!;
  return d;
}
/** facesOf gives every bot a face of its own: no two share a colour or a shape while one is free. */
export function facesOf(names: string[], own: Record<string, Parts> = {}): Record<string, Parts> {
  const colours = new Set<string>();
  const shapes = new Set<string>();
  const out: Record<string, Parts> = {};
  for (const n of names) {
    if (!own[n]) continue;
    out[n] = own[n];
    colours.add(own[n].color);
    shapes.add(own[n].shape);
  }
  const free = (l: string[], x: string, used: Set<string>) => {
    if (used.size >= l.length) used.clear();
    let i = l.indexOf(x);
    while (used.has(l[i])) i = (i + 1) % l.length;
    used.add(l[i]);
    return l[i];
  };
  for (const n of names) {
    if (out[n]) continue;
    const p = pick(n);
    out[n] = { ...p, color: free(KEYS.color, p.color, colours), shape: free(KEYS.shape, p.shape, shapes) };
  }
  return out;
}
// how much lower the hair sits where the top is narrow, and the face where the middle is low
const LOW: Record<string, number> = {
  pentagon: 7,
  gem: 1,
  plus: 2,
  petals: 4,
  puff: 3,
  capsule: 5,
  burst: 4,
  drop: 10,
  flower: 5,
  clover: 7,
  hex: 5,
  wide: 0,
  diamond: 9,
  star: 8,
  tri: 9,
  egg: 5,
};
const DOWN: Record<string, number> = {
  gem: -7,
  dome: 3,
  pentagon: 5,
  shield: -4,
  drop: 9,
  wide: 4,
  tri: 7,
  egg: 6,
  cloud: 6,
  star: 2,
};
// draw is p as an <svg>; the groups eyes, mouth and hair move with face.css when their <svg> is in the page.
export function draw(p: Parts, size: number, mood: Mood | "", key: string): string {
  const id = "f" + key,
    [clip, top] = SHAPES[p.shape],
    [bg, w] = COLORS[p.color],
    ws = w.split("|").map((x) => x.split(" ")),
    [l0, r0, keep = "", under] = EYES[p.eyes],
    [l, r] = mood && !under ? EYES[mood === "glad" ? "happy" : "sleepy"] : [l0, r0],
    mouth = mood ? (mood === "glad" ? "grin" : "line") : p.mouth;
  const z = size <= 26 ? 1.5 : size <= 40 ? 1.32 : size <= 64 ? 1.16 : 1.08;
  return `<svg class="face" xmlns="http://www.w3.org/2000/svg" viewBox="4 2 120 122" width="${size}" height="${size}" fill="none" aria-hidden="true"><defs><clipPath id="${id}">${clip}</clipPath>${ws.map(([x, y, q, c], i) => `<radialGradient id="${id}w${i}" gradientUnits="userSpaceOnUse" cx="${x}" cy="${y}" r="${q}"><stop offset="0" stop-color="${c}"/><stop offset=".3" stop-color="${c}" stop-opacity=".94"/><stop offset=".58" stop-color="${c}" stop-opacity=".62"/><stop offset=".82" stop-color="${c}" stop-opacity=".23"/><stop offset="1" stop-color="${c}" stop-opacity="0"/></radialGradient>`).join("")}</defs><g class="fb"><g clip-path="url(#${id})"><rect width="128" height="128" fill="${bg}"/><g class="fw">${ws.map((_, i) => `<rect x="-20" y="-20" width="168" height="168" fill="url(#${id}w${i})"/>`).join("")}</g><g fill="#211823" color="#211823" stroke-linecap="round" stroke-linejoin="round"><g transform="translate(0 ${top - 9 + (LOW[p.shape] ?? 2)})"><g class="fh">${HAIR[p.hair]}</g></g><g transform="translate(0 ${DOWN[p.shape] ?? 2}) translate(64 64) scale(${z}) translate(-64 -64)"><g class="fx">${EXTRA[p.extra ?? "none"]}${under ? keep : ""}<g class="fe"><g class="fl">${l}</g><g class="fr">${r}</g></g>${under ? "" : keep}<g class="fm">${MOUTH[mouth]}</g></g></g></g></g></g></svg>`;
}
/** colorsOf is a face's four colours. */
export const colorsOf = (p: Parts) => COLORS[p.color][1].split("|").map((x) => x.split(" ")[3]);
