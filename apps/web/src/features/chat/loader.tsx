import { pickTurn, type WebLoader } from "../../lib/loader";
import "./loader.css";

const glyph: Record<Exclude<WebLoader, "Heat Shimmer">, () => preact.JSX.Element> = {
  "Spark Trail": () => <span class="track6">{[0, 10, 20, 30, 40, 50].map((x) => <b style={{ left: x + "px" }} />)}<em /></span>,
  "Cylon Forge": () => <span class="track5">{[0, 10, 20, 30, 40].map((x) => <b style={{ left: x + "px" }} />)}<em /></span>,
  "Ember Wave": () => <span class="bars">{[0, 1, 2, 3, 4].map((k) => <i style={{ animationDelay: -0.14 * k + "s" }} />)}</span>,
  "Star Bloom": () => <i class="star">✷</i>,
  "Braille Orbit": () => <span class="orbit">{[0, 1, 2, 3, 4, 5, 6, 7].map((k) => <b style={{ "--k": k }} />)}</span>,
};

// Working is the live line while a turn runs: the turn's loader and forge verb, then the rate.
export function Working({ id, start, tps }: { id: string; start: string; tps?: string }) {
  const { loader, verb } = pickTurn(id, start);
  return (
    <span class="wl" role="status" aria-label={verb} data-loader={loader}>
      {loader !== "Heat Shimmer" && <span class="wv" aria-hidden="true">{glyph[loader]()}</span>}
      <span class={"wword" + (loader === "Heat Shimmer" ? " shimmer" : "")}>{verb}</span>
      {tps && <span class="tok">· {tps}</span>}
    </span>
  );
}
