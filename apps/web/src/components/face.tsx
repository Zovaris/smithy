import { BLOCKS_AVATARS, renderSvgFromPool, toSvgDataUri } from "@winkfold/avatars/core";

// Face is a bot's face, drawn here from its name: the same name is always the same face, and the name
// goes nowhere. It moves only while the bot works.
export function Face({ name, size, busy }: { name: string; size: number; busy?: boolean }) {
  const svg = renderSvgFromPool(BLOCKS_AVATARS, { name, variant: "blocks", size, motion: busy ? "always" : "off" });
  return <img class="face" src={toSvgDataUri(svg)} width={size} height={size} alt="" />;
}
