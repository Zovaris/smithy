import { type Item, taken } from "./store";

// turnText is an agent turn's prose, what copy and read aloud take.
export const turnText = (it: Item) =>
  it.kind === "agent"
    ? it.parts
        .map((p) => (p.kind === "text" ? p.text : ""))
        .filter(Boolean)
        .join("\n\n")
        .trim()
    : "";

// MAX_TPS is the fastest rate shown; above it the timing is wrong, not the model fast.
const MAX_TPS = 2000;

/** failure is why a turn failed, for a person: a command line's own help is no reason, so it goes under more. */
export function failure(detail = ""): { text: string; more?: string } {
  if (/\busage: smithy\b|\bRun smithy help\b/.test(detail)) return { text: "The agent could not start", more: detail };
  const text = detail.replace(/^smithy agent: /, "");
  return /^exit status \d+$/.test(text) ? { text: "The agent stopped and did not say why", more: text } : { text };
}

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
  const took = !(total >= 0.1)
    ? ""
    : total < 60
      ? total.toFixed(1) + "s"
      : Math.floor(total / 60) + "m " + Math.round(total % 60) + "s";
  const r = (items[k] as { failed?: boolean }).failed ? "" : rateText(sp.tokens, sp.secs, sp.real);
  return { took, tps: r && r + " avg" };
}

// liveRate is the running turn's rate, as the TUI's liveTPS: its reported output tokens, else its
// streamed text at four characters a token (~), over the whole seconds since it began, so it moves
// once a second. "" until a value is known.
export function liveRate(it: Item | undefined, now: number): string {
  if (!it || it.kind !== "agent") return "";
  const secs = Math.floor((now - Date.parse(it.at)) / 1000);
  return it.out ? rateText(it.out, secs, true) : rateText(turnText(it).length / 4, secs, false);
}

// running is the turn in progress: the last item when it is an agent turn and the session works.
export const running = (items: Item[] | undefined, working: boolean) => {
  const it = items?.[taken(items) - 1];
  return working && it?.kind === "agent" ? it : undefined;
};

// speed is the Session block's "38 tok/s last · 35 avg", as the TUI's work block; "" before a
// measured turn.
export function speed(items: Item[] | undefined, updated: string, working: boolean): string {
  const l = (items ?? []).slice(0, taken(items ?? []));
  let last = "";
  for (let k = l.length - 1; k >= 0 && !last; k--) {
    const sp = l[k].kind === "agent" && !(l[k] as { failed?: boolean }).failed ? span(l, k, updated, working) : null;
    if (sp) last = rateText(sp.tokens, sp.secs, sp.real);
  }
  const avg = sessionRate(l, updated, working);
  if (!last || !avg) return "";
  return last + " last · " + (avg.real ? "" : "~") + Math.round(avg.rate) + " avg";
}

// sessionRate is a session's average output tok/s: all output tokens over all streaming time of
// its finished turns that streamed for at least a second. Null when none did.
export function sessionRate(
  items: Item[] | undefined,
  updated: string,
  running: boolean,
): { rate: number; real: boolean } | null {
  let tokens = 0,
    secs = 0,
    real = true;
  const l = (items ?? []).slice(0, taken(items ?? []));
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

// clockFmt is built once: toLocaleTimeString builds a formatter on every call, and every answer's
// footer asks for one on each streamed token.
const clockFmt = new Intl.DateTimeFormat([], { hour: "numeric", minute: "2-digit" });

// clock is when a turn happened: "Just now" in its first minute, else the local time of day.
export function clock(at: string, now = Date.now()): string {
  const t = Date.parse(at);
  if (!t) return "";
  if (now - t < 60_000) return "Just now";
  return clockFmt.format(new Date(t));
}
