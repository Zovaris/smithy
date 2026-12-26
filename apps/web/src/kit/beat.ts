// One clock for all that moves without end: the forge, the lines, a face at work, the dots that beat.
// The browser would run each at the rate of the screen, 60 or 120 times a second for as long as
// anybody works; here they all move together, 30 times a second while a face moves and 24 when only
// the fire does. A hidden page gets no frames, so nothing runs.
const FACES = 1000 / 30,
  FIRE = 1000 / 24;
type Beat = (t: number) => void;
const on = new Set<Beat>();
let frame = 0,
  wait: ReturnType<typeof setTimeout> | undefined;

const ask = () => {
  wait = undefined;
  frame = requestAnimationFrame(run);
};
function run(t: number) {
  frame = 0;
  on.forEach((f) => f(t));
  // A little early: the frame that comes next then falls on the beat, whatever the screen's rate.
  if (on.size) wait = setTimeout(ask, (held.size ? FACES : FIRE) - 8);
}

/** beat calls f on each beat, with the time in milliseconds, until the function it returns is called. */
export function beat(f: Beat): () => void {
  on.add(f);
  if (!frame && !wait) ask();
  return () => {
    on.delete(f);
    if (on.size) return;
    clearTimeout(wait);
    cancelAnimationFrame(frame);
    wait = undefined;
    frame = 0;
  };
}

// The endless animations of the style sheets (kit.css, face.css, pages.css) that go by the beat. What
// turns while something loads stays the browser's: it is short.
const ENDLESS = new Set(["breathe", "look", "drift", "pulse", "shim"]);
const held = new Map<Animation, number>();
let stop: (() => void) | undefined;
const move = (t: number) => {
  // One whose element left, or stopped working, is over. All are asked first: a question after a
  // move makes the browser work out the styles again.
  held.forEach((_, a) => a.playState !== "paused" && held.delete(a));
  held.forEach((from, a) => (a.currentTime = t - from));
  if (held.size) return;
  stop?.();
  stop = undefined;
};

/** keepTime takes the endless animations from the browser's clock to the beat, each as it starts. */
export function keepTime(root: Document = document): void {
  root.addEventListener(
    "animationstart",
    (e) => {
      if (!ENDLESS.has(e.animationName)) return;
      for (const a of (e.target as Element).getAnimations({ subtree: !!e.pseudoElement })) {
        if ((a as CSSAnimation).animationName !== e.animationName || held.has(a)) continue;
        held.set(a, performance.now() - Number(a.currentTime ?? 0));
        a.pause();
      }
      if (held.size) stop ??= beat(move);
    },
    true,
  );
}
