import { Face } from "../kit/face";

/** BotFace is the kit's Face, for the chat files that still ask for it by this name. */
export default ({ name, size, busy }: { name: string; size: number; busy?: boolean }) => (
  <Face n={name} z={size} mood={busy ? "busy" : ""} />
);
