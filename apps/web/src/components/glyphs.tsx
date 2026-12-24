// Glyphs are the line icons only lazy pages draw (same grid and stroke as icons.tsx), kept out
// of the first load.
const P = {
  refresh: "M21 12a9 9 0 0 1-15.5 6.2M3 12a9 9 0 0 1 15.5-6.2M18.5 3v3h-3M5.5 21v-3h3",
  trash: "M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3",
  arrow: "M5 12h14M13 6l6 6-6 6",
  pin: "M12 17v5M8 3h8l-1 6 3 4H6l3-4z",
  pen: "M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z",
  play: "M7 4.5v15l12-7.5z",
  down: "m6 9 6 6 6-6",
  dots: "M4.5 12h1.5M11.25 12h1.5M18 12h1.5",
  check: "m5 12 5 5 9-10",
  x: "M18 6 6 18M6 6l12 12",
  copy: "M9 9h11v11H9zM5 15H4V4h11v1",
  speak: "M11 5 6 9H3v6h3l5 4zM15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13",
  fork: "M6 3v12M6 15a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM18 3a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM18 9a9 9 0 0 1-9 9",
  filter: "M4 6h16M7 12h10M10 18h4",
  folder: "M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z",
};
export type Glyph = keyof typeof P;

export const G = ({ n }: { n: Glyph }) => (
  <svg class="i" viewBox="0 0 24 24" aria-hidden="true">
    <path d={P[n]} />
  </svg>
);
