import type { Item } from "./store";

// turnText is an agent turn's prose, what copy and read aloud take.
export const turnText = (it: Item) => (it.kind === "agent" ? it.parts.map((p) => (p.kind === "text" ? p.text : "")).filter(Boolean).join("\n\n").trim() : "");

// turnMeta is the muted line under an answer, as the TUI's turn footer has it: how long the turn
// took (from its start to the next item, or to the session's last update while it is the last
// one) and its output rate at about four characters a token, the TUI's estimate. It stays
// empty for a turn still running.
export function turnMeta(items: Item[], k: number, updated: string, running: boolean): { took: string; tps: string } {
  const it = items[k];
  const last = k === items.length - 1;
  if (!it || (last && running)) return { took: "", tps: "" };
  const end = Date.parse(last ? updated : items[k + 1].at);
  const secs = (end - Date.parse(it.at)) / 1000;
  if (!(secs > 0)) return { took: "", tps: "" };
  const took = secs < 60 ? secs.toFixed(1) + "s" : Math.floor(secs / 60) + "m " + Math.round(secs % 60) + "s";
  const rate = turnText(it).length / 4 / secs;
  return { took, tps: rate >= 1 ? "~" + Math.round(rate) + " tok/s" : "" };
}

// clock is when a turn happened: "Just now" in its first minute, else the local time of day.
export function clock(at: string, now = Date.now()): string {
  const t = Date.parse(at);
  if (!t) return "";
  if (now - t < 60_000) return "Just now";
  return new Date(t).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
}
