import type { IconName } from "@zovaris/sephiro/icon";

// The shell's line icons (24px grid, 1.5 stroke) stay local: the first screen loads before any
// Sephiro module, and Sephiro's icon set is one shared file that would pull every glyph a lazy
// screen uses into the first load. Lazy screens draw Sephiro's Icon.
const P = {
  menu: "M4 6h16M4 12h16M4 18h16",
  panel: "M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM9 3v18",
  plus: "M12 5v14M5 12h14",
  archive: "M3 4h18v4H3zM5 8v11a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8M10 12h4",
  gear: "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z",
  moon: "M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9z",
  sun: "M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4",
  server: "M5 4h14a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM5 13h14a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2zM7 7.5h.01M7 16.5h.01",
  x: "M18 6 6 18M6 6l12 12",
  bolt: "M13 2 4 14h7l-1 8 9-12h-7z",
  msg: "M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z",
  book: "M4 19.5A2.5 2.5 0 0 1 6.5 17H20V2H6.5A2.5 2.5 0 0 0 4 4.5zM4 19.5A2.5 2.5 0 0 0 6.5 22H20v-5",
  grid: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z",
  plan: "M9 6h11M9 12h11M9 18h11M4 6h1M4 12h1M4 18h1",
  chart: "M4 20V10M10 20V4M16 20v-7M22 20H2",
  layers: "m12 2 10 5-10 5L2 7zM2 17l10 5 10-5M2 12l10 5 10-5",
  clock: "M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM12 6v6l4 2",
  term: "m4 17 6-5-6-5M12 19h8",
  inbox: "M22 12h-6l-2 3h-4l-2-3H2M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z",
  gauge: "M12 14l4-4M3.3 19a10 10 0 1 1 17.4 0z",
  dots: "M4 12h2M11 12h2M18 12h2",
  chev: "m9 6 6 6-6 6",
  search: "M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM21 21l-4.3-4.3",
  updown: "m7 15 5 5 5-5M7 9l5-5 5 5",
  branch: "M6 3v12M18 9a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM6 21a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM18 9a9 9 0 0 1-9 9",
  pen: "M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z",
};
export type ShellIcon = keyof typeof P;

export const I = ({ n, sm }: { n: ShellIcon; sm?: boolean }) => (
  <svg class={"i" + (sm ? " sm" : "")} viewBox="0 0 24 24" aria-hidden="true">
    <path d={P[n]} />
  </svg>
);

// The smithy mark, the spark grid: a 5x5 grid of dots that shrink away from the struck corner
// (bottom left), the hottest in the accent. The app icon draws the same grid 7x7 at large sizes.
const DOTS = [...Array(25)].map((_, i) => {
  const x = i % 5, y = (i / 5) | 0, d = Math.hypot(x, 4 - y) / 4;
  return [2.4 + x * 4.8, 2.4 + y * 4.8, Math.max(0.9, 2.3 - d * 1.54), d < 0.4] as const;
});
export const Mark = () => (
  <svg class="mark" viewBox="0 0 24 24" aria-hidden="true">
    {DOTS.map(([x, y, r, h]) => <circle cx={x} cy={y} r={r} class={h ? "h" : undefined} />)}
  </svg>
);

// toolIcon picks an icon by what a tool does.
export function toolIcon(name: string): IconName {
  const n = name.toLowerCase();
  if (/edit|write|patch|apply|replace/.test(n)) return "pen";
  if (/bash|shell|exec|run|command/.test(n)) return "term";
  if (/grep|glob|search|find|ls/.test(n)) return "search";
  if (/fetch|web|http/.test(n)) return "globe";
  return "file";
}
