// The opening, once in each tab: the face is born and winks, the row of bots comes out from the middle
// and the rest rises. Only the home plays it, and only when the app opened there.
import { play } from "../../kit/face";
import { OUT, still } from "../../kit/move";

const KEY = "smithy.opened";
/** firstTime says whether this tab opened on the home and has not played it; it answers yes once. */
export function firstTime(): boolean {
  try {
    if (sessionStorage.getItem(KEY)) return false;
    sessionStorage.setItem(KEY, "1");
  } catch {
    return false;
  }
  const at = performance.getEntriesByType("navigation")[0]?.name.split("#")[1] ?? "";
  return !still() && /^\/?(new)?$|^token=[^/]*$/.test(at);
}

export function opening(home: HTMLElement): void {
  const one = (e: Element | null | undefined, frames: Keyframe[], duration: number, delay: number, easing = OUT) =>
    e?.animate(frames, { duration, delay, easing, fill: "backwards" });
  const show = [{ opacity: 0 }, { opacity: 1 }];
  const rise = [
    { opacity: 0, transform: "translateY(22px)" },
    { opacity: 1, transform: "none" },
  ];
  const $ = (s: string) => document.querySelector(s);
  one($(".back"), show, 1300, 120);
  const hero = home.querySelector('[data-fly="hero"]');
  one(
    hero,
    [
      { transform: "translateY(26px) scale(.2)", opacity: 0 },
      { transform: "translateY(-10px) scale(1.12)", opacity: 1, offset: 0.55 },
      { transform: "none", opacity: 1 },
    ],
    620,
    80,
  );
  setTimeout(() => play(hero?.querySelector(".face"), "wink"), 900);
  for (const e of document.querySelectorAll(".dock .tile, .dock hr")) {
    const r = e.getBoundingClientRect();
    const x = r.left + r.width / 2 - innerWidth / 2;
    const from = { transform: `translate(${-x * 0.22}px,-20px) scale(.4)`, opacity: 0 };
    one(e, [from, { transform: "none", opacity: 1 }], 560, 300 + Math.abs(x) * 0.55, "cubic-bezier(.2,1.3,.4,1)");
  }
  one($(".bar .l"), show, 420, 620);
  one($(".bar .r"), show, 420, 620);
  home.querySelectorAll("h1, .slot, section").forEach((e, i) => one(e, rise, 560, 260 + Math.min(i, 4) * 80));
}
