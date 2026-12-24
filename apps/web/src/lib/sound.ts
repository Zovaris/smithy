// Short sounds for what the daemon tells you. All are the same struck bar of warm metal, made here with
// Web Audio: rising when something needs you, whole when it finishes, low and falling when it fails,
// and a light tap when a bot writes. Nothing plays before your first click or key, for the session you
// are looking at (lib/news.ts keeps that quiet), or in more than one tab.
import { loadSettings, setSetting } from "./actions";
import type { Notice } from "./inbox";
import { live } from "./live";

export type Kind = "needs" | "done" | "failed" | "bot";
export type Sounds = { on: boolean; volume: number } & Record<Kind, boolean>;
export const KINDS: Kind[] = ["needs", "done", "failed", "bot"];
export const DEFAULT: Sounds = { on: true, volume: 50, needs: true, done: true, failed: true, bot: true };
/** MOMENT is how long one sound stands for everything that happens. */
export const MOMENT = 1500;

type Note = { f: number; at: number; len: number; g: number };
// D and its fourth, fifth and octave, so any two sound well together.
export const NOTES: Record<Kind, Note[]> = {
  needs: [
    { f: 440, at: 0, len: 0.2, g: 0.8 },
    { f: 587.3, at: 0.11, len: 0.27, g: 1 },
  ],
  done: [
    { f: 293.7, at: 0, len: 0.36, g: 0.9 },
    { f: 440, at: 0.012, len: 0.3, g: 0.45 },
  ],
  failed: [
    { f: 220, at: 0, len: 0.2, g: 1 },
    { f: 146.8, at: 0.12, len: 0.26, g: 1 },
  ],
  bot: [{ f: 587.3, at: 0, len: 0.17, g: 0.6 }],
};
// The overtones of a bar that is free at both ends: what makes it iron and not a flute.
const BAR = [
  [1, 1, 1],
  [2.756, 0.22, 0.45],
  [5.404, 0.07, 0.2],
];

/** soundOf is the kind of sound a notice makes. */
export function soundOf(kind: string, bot: boolean): Kind {
  if (/fail|red|error|down|stuck|limit/.test(kind)) return "failed";
  if (/^(session_done|pr_merged|spec_written)$/.test(kind)) return bot && kind === "session_done" ? "bot" : "done";
  return "needs";
}
const RANK: Kind[] = ["failed", "needs", "bot", "done"];
/** loudest is the one sound for several things at once: the one that matters most, of those that are on. */
export const loudest = (l: Kind[], s: Sounds): Kind | undefined =>
  s.on && s.volume > 0 ? RANK.find((k) => l.includes(k) && s[k]) : undefined;

/** read takes the choices from the settings (ui.sounds and its family). */
export function read(rows: { key: string; value: string }[]): Sounds {
  const v = (k: string) => rows.find((r) => r.key === "ui.sounds" + k)?.value;
  const on = (k: string) => v(k) !== "false";
  const n = Number(v("_volume") ?? DEFAULT.volume);
  return {
    on: on(""),
    volume: Number.isFinite(n) ? Math.min(100, Math.max(0, n)) : DEFAULT.volume,
    needs: on("_needs"),
    done: on("_done"),
    failed: on("_failed"),
    bot: on("_bot"),
  };
}
let now: Sounds | undefined;
let asked = 0;
const FRESH = 30_000; // another browser may have changed them
export async function loadSounds(): Promise<Sounds> {
  now = read((await loadSettings()).settings);
  asked = Date.now();
  return now;
}
export async function saveSounds(k: "on" | "volume" | Kind, v: boolean | number): Promise<void> {
  await setSetting("ui.sounds" + (k === "on" ? "" : "_" + k), String(v));
  if (now) now = { ...now, [k]: v };
}

/** strike writes a sound into any audio context, from its time t on. */
export function strike(ctx: BaseAudioContext, kind: Kind, volume: number, t = ctx.currentTime): void {
  const out = ctx.createGain(),
    warm = ctx.createBiquadFilter();
  out.gain.value = (volume / 100) ** 1.6 * 0.3; // the ear hears loudness as a curve
  warm.type = "lowpass";
  warm.frequency.value = 2600;
  warm.connect(out).connect(ctx.destination);
  for (const n of NOTES[kind])
    for (const [ratio, level, life] of BAR) {
      const o = ctx.createOscillator(),
        g = ctx.createGain(),
        a = t + n.at,
        end = a + n.len * life;
      o.frequency.value = n.f * ratio;
      g.gain.setValueAtTime(0, a);
      g.gain.linearRampToValueAtTime(n.g * level, a + 0.006);
      g.gain.exponentialRampToValueAtTime(0.0008, end - 0.005);
      g.gain.linearRampToValueAtTime(0, end);
      o.connect(g).connect(warm);
      o.start(a);
      o.stop(end);
    }
}
let ctx: AudioContext | undefined;
/** wake is called in a click or a key: the first time a browser lets a page make a sound. */
function wake(): void {
  if (typeof AudioContext === "undefined") return;
  ctx ??= new AudioContext({ latencyHint: "interactive" });
  if (ctx.state === "suspended") void ctx.resume().catch(() => {});
}
/** play is a sound on demand: the buttons in Settings. */
export function play(kind: Kind, volume = now?.volume ?? DEFAULT.volume): void {
  wake();
  if (ctx) strike(ctx, kind, volume, ctx.currentTime + 0.01);
}

const LAST = "smithy.sound";
// mine says whether this tab is the one that plays for notice id: the first to get here.
async function mine(id: number): Promise<boolean> {
  const take = () => {
    try {
      const [was, at] = (localStorage.getItem(LAST) ?? "").split(" ").map(Number);
      const age = Date.now() - at;
      if (was === id || (age >= 0 && age < MOMENT)) return false;
      localStorage.setItem(LAST, id + " " + Date.now());
    } catch {
      // storage blocked: every tab is on its own
    }
    return true;
  };
  return navigator.locks ? navigator.locks.request(LAST, take) : take();
}

let heard: { kind: Kind; id: number }[] = [];
let turn: ReturnType<typeof setTimeout> | undefined;
async function ring(): Promise<void> {
  const l = heard;
  heard = [];
  turn = undefined;
  if (ctx?.state !== "running" || document.querySelector(".calm")) return;
  const s = now && Date.now() - asked < FRESH ? now : await loadSounds().catch(() => now);
  const kind =
    s &&
    loudest(
      l.map((x) => x.kind),
      s,
    );
  if (kind && (await mine(Math.max(...l.map((x) => x.id))))) strike(ctx, kind, s.volume, ctx.currentTime + 0.01);
}

/** startSounds listens for news until the function it returns is called. */
export function startSounds(): () => void {
  const news = (e: Event) => {
    const n = (e as CustomEvent<Notice>).detail;
    heard.push({ kind: soundOf(n.kind, !!(n.session && live().store.sessions[n.session]?.bot)), id: n.id });
    turn ??= setTimeout(() => void ring(), 60); // what comes together makes one sound
  };
  const first = () => {
    wake();
    if (ctx?.state === "running") GESTURES.forEach((g) => removeEventListener(g, first, true));
  };
  const GESTURES = ["pointerup", "keydown"];
  GESTURES.forEach((g) => addEventListener(g, first, true));
  addEventListener("smithy:news", news);
  return () => {
    GESTURES.forEach((g) => removeEventListener(g, first, true));
    removeEventListener("smithy:news", news);
  };
}
