import type { Item } from "./store";

// turnText is an agent turn's prose, what copy and read aloud take.
export const turnText = (it: Item) => (it.kind === "agent" ? it.parts.map((p) => (p.kind === "text" ? p.text : "")).filter(Boolean).join("\n\n").trim() : "");

// MAX_TPS is the fastest rate shown; above it the timing is wrong, not the model fast.
const MAX_TPS = 2000;

type Span = { secs: number; tokens: number; real: boolean } | null;

// span is a finished agent turn's streaming time, from its first event to its last (or, without
// that, to the next item or the session's last update), or the model's own step times when the
// harness sent them (OpenCode, codex: their text comes whole). A turn whose text came whole with
// no step times (agy, cursor, pi, dsh, grok…) is timed from its prompt instead, an estimate that
// includes the harness starting up, so its rate shows with ~. Its output tokens: the daemon's count
// when it reported one, else about four characters a token. Null while it runs or when untimed.
export function span(items: Item[], k: number, updated: string, running: boolean): Span {
  const it = items[k];
  const last = k === items.length - 1;
  if (!it || it.kind !== "agent" || (last && running)) return null;
  const end = Date.parse(it.end ?? (last ? updated : items[k + 1].at));
  let secs = it.gen ? it.gen / 1000 : (end - Date.parse(it.at)) / 1000;
  if (!(secs >= 0)) return null;
  let rough = false;
  const prev = items[k - 1];
  if (!it.gen && secs < 1 && prev?.kind === "you" && (end - Date.parse(prev.at)) / 1000 >= 1) {
    secs = (end - Date.parse(prev.at)) / 1000;
    rough = true;
  }
  return it.out ? { secs, tokens: it.out, real: !rough } : { secs, tokens: turnText(it).length / 4, real: false };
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
// It stays empty for a turn still running, and the rate for a failed one (its text is an error).
export function turnMeta(items: Item[], k: number, updated: string, running: boolean): { took: string; tps: string } {
  const sp = span(items, k, updated, running);
  if (!sp) return { took: "", tps: "" };
  const prev = items[k - 1];
  const start = Date.parse(items[k].at);
  const from = prev?.kind === "you" && Date.parse(prev.at) <= start ? Date.parse(prev.at) : start;
  const total = sp.secs + (start - from) / 1000;
  const took = !(total >= 0.1) ? "" : total < 60 ? total.toFixed(1) + "s" : Math.floor(total / 60) + "m " + Math.round(total % 60) + "s";
  return { took, tps: (items[k] as { failed?: boolean }).failed ? "" : rateText(sp.tokens, sp.secs, sp.real) };
}

// sessionRate is a session's average output tok/s: all output tokens over all streaming time of
// its finished turns that streamed for at least a second. Null when none did.
export function sessionRate(items: Item[] | undefined, updated: string, running: boolean): { rate: number; real: boolean } | null {
  let tokens = 0, secs = 0, real = true;
  const l = items ?? [];
  l.forEach((_, k) => {
    const sp = span(l, k, updated, running);
    if (!sp || (l[k] as { failed?: boolean }).failed || sp.secs < 1 || !(sp.tokens > 0)) return;
    tokens += sp.tokens;
    secs += sp.secs;
    real = real && sp.real;
  });
  const rate = secs ? tokens / secs : 0;
  return rate >= 1 && rate <= MAX_TPS ? { rate, real } : null;
}

// clock is when a turn happened: "Just now" in its first minute, else the local time of day.
export function clock(at: string, now = Date.now()): string {
  const t = Date.parse(at);
  if (!t) return "";
  if (now - t < 60_000) return "Just now";
  return new Date(t).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
}
