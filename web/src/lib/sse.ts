// The /v1/events SSE fallback for the live channel (ADR 0018), read with fetch (EventSource cannot
// send the bearer token). It resumes after last() on reconnect. Loaded lazily from live.ts.
import { api } from "./auth";
import type { Ev } from "./model";

// poll attaches a live.ts watch on the SSE fallback: its topic is not pushed here, so every 30 s.
export function poll(w: { f: () => void; off?: () => void }) {
  const i = setInterval(w.f, 30000);
  w.off = () => clearInterval(i);
}

export async function stream(last: () => number, push: (e: Ev) => void, state: (conn: "connected" | "reconnecting", error: string) => void) {
  for (let wait = 500; ; wait = Math.min(wait * 2, 10000)) {
    try {
      const r = await api("/v1/events", { headers: { Accept: "text/event-stream", "Last-Event-ID": String(last()) } });
      if (!r.ok || !r.body) throw new Error("HTTP " + r.status);
      state("connected", "");
      wait = 500;
      const rd = r.body.pipeThrough(new TextDecoderStream()).getReader();
      let buf = "";
      for (;;) {
        const { value, done } = await rd.read();
        if (done) break;
        const p = parseSSE(buf + value);
        buf = p.rest;
        for (const f of p.frames) {
          try {
            push(JSON.parse(f.data) as Ev);
          } catch {
            /* a frame that is not an event is skipped */
          }
        }
      }
      throw new Error("stream closed");
    } catch (e) {
      state("reconnecting", String((e as Error).message ?? e));
      await new Promise((ok) => setTimeout(ok, wait));
    }
  }
}

export function parseSSE(buf: string): { frames: { id: string; data: string }[]; rest: string } {
  const parts = buf.replace(/\r\n?/g, "\n").split("\n\n");
  const rest = parts.pop() ?? "";
  const frames: { id: string; data: string }[] = [];
  for (const p of parts) {
    let id = "";
    const data: string[] = [];
    for (const l of p.split("\n")) {
      if (l.startsWith("id:")) id = l.slice(3).trim();
      else if (l.startsWith("data:")) data.push(l.slice(5).replace(/^ /, ""));
    }
    if (data.length) frames.push({ id, data: data.join("\n") });
  }
  return { frames, rest };
}
