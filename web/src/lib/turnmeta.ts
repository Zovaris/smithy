import type { Item } from "./store";

// turnText is an agent turn's prose, what copy and read aloud take.
export const turnText = (it: Item) => (it.kind === "agent" ? it.parts.map((p) => (p.kind === "text" ? p.text : "")).filter(Boolean).join("\n\n").trim() : "");

// MAX_TPS is the fastest rate shown; above it the timing is wrong, not the model fast.
const MAX_TPS = 2000;

type Span = { secs: number; tokens: number; real: boolean } | null;

// span is a finished agent turn's streaming time, from its first event to its last (or, without
// that, to the next item or the session's last update), and its output tokens: the daemon's count
// when it reported one, else about four characters a token. Null while it runs or when untimed.
export function span(items: Item[], k: number, updated: string, running: boolean): Span {
  const it = items[k];
  const last = k === items.length - 1;
  if (!it || it.kind !== "agent" || (last && running)) return null;
  const end = Date.parse(it.end ?? (last ? updated : items[k + 1].at));
  const secs = (end - Date.parse(it.at)) / 1000;
  if (!(secs >= 0)) return null;
  return it.out ? { secs, tokens: it.out, real: true } : { secs, tokens: turnText(it).length / 4, real: false };
}

// rateText is a tok/s figure, or "" when the time is under a second or the rate is not believable.
export function rateText(tokens: number, secs: number, real: boolean): string {
  if (!(secs >= 1) || !(tokens > 0)) return "";
  const r = tokens / secs;
  if (r < 1 || r > MAX_TPS) return "";
  return (real ? "" : "~") + Math.round(r) + " tok/s";
}

// turnMeta is the muted line under an answer, as the TUI's turn footer has it: how long the turn
// took (from the prompt before it to its last event) and its output rate over its streaming time,
// the daemon's token count when it sent one, else the TUI's four-characters-a-token estimate.
// It stays empty for a turn still running.
export function turnMeta(items: Item[], k: number, updated: string, running: boolean): { took: string; tps: string } {
  const sp = span(items, k, updated, running);
  if (!sp) return { took: "", tps: "" };
  const prev = items[k - 1];
  const start = Date.parse(items[k].at);
  const from = prev?.kind === "you" && Date.parse(prev.at) <= start ? Date.parse(prev.at) : start;
  const total = sp.secs + (start - from) / 1000;
  const took = !(total >= 0.1) ? "" : total < 60 ? total.toFixed(1) + "s" : Math.floor(total / 60) + "m " + Math.round(total % 60) + "s";
  return { took, tps: rateText(sp.tokens, sp.secs, sp.real) };
}

// sessionRate is a session's average output tok/s: all output tokens over all streaming time of
// its finished turns that streamed for at least a second. Null when none did.
export function sessionRate(items: Item[] | undefined, updated: string, running: boolean): { rate: number; real: boolean } | null {
  let tokens = 0, secs = 0, real = true;
  const l = items ?? [];
  l.forEach((_, k) => {
    const sp = span(l, k, updated, running);
    if (!sp || sp.secs < 1 || !(sp.tokens > 0)) return;
    tokens += sp.tokens;
    secs += sp.secs;
    real = real && sp.real;
  });
  const rate = secs ? tokens / secs : 0;
  return rate >= 1 && rate <= MAX_TPS ? { rate, real } : null;
}

export const rateLabel = (r: { rate: number; real: boolean } | null) => (r ? (r.real ? "" : "~") + Math.round(r.rate) + " tok/s" : "");

// clock is when a turn happened: "Just now" in its first minute, else the local time of day.
export function clock(at: string, now = Date.now()): string {
  const t = Date.parse(at);
  if (!t) return "";
  if (now - t < 60_000) return "Just now";
  return new Date(t).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
}
