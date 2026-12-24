import { BAUHAUS_AVATARS, renderSvgFromPool, toSvgDataUri } from "@winkfold/avatars/core";

// Face is a bot's face: the one its file names, else the one its name gives, always the same. It is drawn
// here and the name goes nowhere. It moves only while the bot works.
export function Face({ name, face, size, busy }: { name: string; face?: string; size: number; busy?: boolean }) {
  const svg = renderSvgFromPool(BAUHAUS_AVATARS, {
    name,
    avatar: face && "bauhaus/" + face,
    variant: "bauhaus",
    size,
    motion: busy ? "always" : "off",
  });
  return <img class="face" src={toSvgDataUri(svg)} width={size} height={size} alt="" />;
}
