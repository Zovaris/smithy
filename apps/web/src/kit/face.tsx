// Who is who: a bot is a drawn face (faces.ts), a session the mark of its harness on a tile.
import { useLayoutEffect, useMemo, useRef, useState } from "preact/hooks";
import Mark from "../components/marks";
import { facedBefore, useBots } from "../lib/bots";
import { usePref } from "../lib/prefs";
import { draw, facesOf, type Mood, parse, type Parts, pick } from "./faces";
import { still } from "./move";
import "./face.css";

export type { Mood, Parts };
/** Harness is an agent's mark on its tile. state adds the working or failed look. */
export const Harness = ({ a, z = 36, state = "" }: { a: string; z?: number; state?: string }) => (
  <span class={`hx ${state}`} style={{ width: z, height: z, "--z": z }}>
    <Mark agent={a} />
  </span>
);

/** useFaces is every bot's face, so no two look alike while there are faces to give. */
export function useFaces(): Record<string, Parts> {
  const { list } = useBots();
  return useMemo(() => {
    const l = list?.bots ?? facedBefore() ?? [];
    const own = Object.fromEntries(l.flatMap((b) => (b.face ? [[b.name, parse(b.face, b.name)] as const] : [])));
    return facesOf(l.map((b) => b.name).sort(), own);
  }, [list]);
}

// Each drawing names its own gradients. useId starts over in every window drawn outside the page (a portal),
// and two faces with one name take the colours of the first.
let drawn = 0;
type P = { n: string; parts?: Parts; z: number; mood?: Mood | "busy" | ""; cls?: string; fly?: string };
/** Face draws a bot. The drawing changes only when its expression does; working or blinking is a class on it. */
export function Face({ n, parts, z, mood = "", cls = "", fly }: P) {
  const faces = useFaces();
  const moves = usePref("faces", "on") !== "off";
  const p = parts ?? faces[n] ?? pick(n);
  const ref = useRef<HTMLSpanElement>(null);
  const [id] = useState(() => "face" + ++drawn);
  const look: Mood | "" = mood === "glad" || mood === "off" ? mood : "";
  const key = Object.values(p).join();
  const html = useMemo(() => draw(p, z, look, id), [key, z, look, id]);
  useLayoutEffect(() => {
    const f = ref.current?.querySelector(".face");
    f?.setAttribute(
      "class",
      ["face", mood === "busy" && "busy", mood === "glad" && "hop", cls].filter(Boolean).join(" "),
    );
  }, [html, mood, cls]);
  return (
    <span
      class={moves ? "f" : "f still"}
      ref={ref}
      data-fly={fly}
      data-face={n}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}

/** Who is the picture of a bot, else of an agent. */
export const Who = ({
  bot,
  agent,
  z = 36,
  state = "",
}: {
  bot?: string;
  agent?: string;
  z?: number;
  state?: string;
}) =>
  bot ? (
    <Face n={bot} z={z} mood={state === "work" ? "busy" : state === "off" ? "off" : ""} />
  ) : (
    <Harness a={agent ?? ""} z={z} state={state} />
  );

/** play runs a one-shot movement on a face; asking again while it runs changes nothing. */
export function play(f: Element | null | undefined, k: "blink" | "wink" | "hop", ms = 640): void {
  if (!f || still() || f.classList.contains(k)) return;
  f.classList.add(k);
  setTimeout(() => f.classList.remove(k), ms);
}
