import type { Mark } from "../lib/automations";

/** percent is how far into its day a time is. */
export const percent = (t: Date) => ((t.getHours() + t.getMinutes() / 60) / 24) * 100;

/** near puts together the runs whose pictures would cover each other on the line of the day: those
    less than gap percent after the first of their group. What was done never joins what is to come. */
export function near(day: Mark[], gap: number): Mark[][] {
  const out: Mark[][] = [];
  for (const m of day) {
    const g = out.at(-1);
    if (g && g[0].past === m.past && percent(m.at) - percent(g[0].at) < gap) g.push(m);
    else out.push([m]);
  }
  return out;
}

/** nameFrom is what was typed as a name the daemon takes: small letters, numbers and hyphens. */
export const nameFrom = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-/, "")
    .slice(0, 43);
