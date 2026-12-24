import { useMemo } from "preact/hooks";
import { useBots } from "../lib/bots";
import { Face, facesOf } from "./face";

// BotFace is the face of the bot name, the same one wherever it shows.
export default function BotFace({ name, size, busy }: { name: string; size: number; busy?: boolean }) {
  const { list } = useBots();
  const faces = useMemo(() => facesOf(list?.bots ?? []), [list]);
  return <Face face={faces.get(name) ?? facesOf([{ name }]).get(name)} size={size} busy={busy} />;
}
