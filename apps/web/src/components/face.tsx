import { BLOOM_AVATARS, renderSvgFromPool, resolveFromPool, toSvgDataUri } from "@winkfold/avatars/core";

// facesOf gives each bot its face: the one its file names, else the one its name gives, or the next free
// one when another bot has that. Faces repeat only when there are more bots than faces.
export function facesOf(bots: { name: string; face?: string }[]): Map<string, string> {
  const all = BLOOM_AVATARS.map((a) => a.slug);
  const out = new Map(bots.filter((b) => b.face).map((b) => [b.name, b.face as string]));
  const used = new Set(out.values());
  for (const { name } of bots) {
    if (out.has(name)) continue;
    const at = all.indexOf(resolveFromPool(BLOOM_AVATARS, { name, variant: "bloom" }).slug);
    const f = all.map((_, i) => all[(at + i) % all.length]).find((x) => !used.has(x)) ?? all[at];
    out.set(name, f);
    used.add(f);
  }
  return out;
}

// Face is drawn here, and the bot's name goes nowhere. It moves only while the bot works.
export function Face({ face, size, busy }: { face?: string; size: number; busy?: boolean }) {
  const svg = renderSvgFromPool(BLOOM_AVATARS, {
    name: face,
    avatar: "bloom/" + face,
    variant: "bloom",
    size,
    motion: busy ? "always" : "off",
  });
  return <img class="face" src={toSvgDataUri(svg)} width={size} height={size} alt="" />;
}
