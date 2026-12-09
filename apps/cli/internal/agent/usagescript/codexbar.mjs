// Runs a CodexBar custom provider script (a file that calls defineProvider({ id, fetchUsage }))
// and prints smithy's usage report: node codexbar.mjs <script.js>. The script's primary,
// secondary and tertiary windows become windows; its other rows are CodexBar's own and are left.
// When smithy passes the bound provider's key (SMITHY_API_KEY), it replaces the Bearer token of
// the script's requests, so the script needs no key of its own.
import { readFileSync } from "node:fs";
import vm from "node:vm";

const file = process.argv[2];
const key = process.env.SMITHY_API_KEY || "";
let provider;
const fail = new Proxy({}, { get: (_, kind) => (msg) => Object.assign(new Error(String(msg ?? kind)), { kind }) });

async function request(method, url, o = {}) {
  const headers = { ...(o.headers || {}) };
  if (key) for (const h of Object.keys(headers)) if (h.toLowerCase() === "authorization" && /^Bearer\s/i.test(headers[h])) headers[h] = "Bearer " + key;
  const res = await fetch(url, { method, headers, body: o.body, signal: AbortSignal.timeout(15000), redirect: "error" });
  const bodyText = await res.text();
  return { status: res.status, statusCode: res.status, bodyText, body: bodyText, headers: Object.fromEntries(res.headers) };
}

const ctx = {
  http: { get: (u, o) => request("GET", u, o), post: (u, o) => request("POST", u, o), request: (o) => request(o.method || "GET", o.url, o) },
  date: {
    nowMillis: () => Date.now(),
    now: () => new Date(),
    addMonths(d, n) { const x = new Date(d); x.setUTCMonth(x.getUTCMonth() + n); return x; },
  },
  env: { timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone },
  settings: {}, fail,
  log: (...a) => console.error(...a),
};

try {
  vm.runInNewContext(readFileSync(file, "utf8"), { defineProvider: (p) => { provider = p; }, console: { log: ctx.log, warn: ctx.log, error: ctx.log } }, { filename: file });
  if (!provider || typeof provider.fetchUsage !== "function") throw new Error("the script did not call defineProvider({ fetchUsage })");

  const s = await provider.fetchUsage(ctx);
  const windows = [];
  for (const k of ["primary", "secondary", "tertiary"]) {
    const w = s?.[k];
    if (!w || typeof w.usedPercent !== "number" || !Number.isFinite(w.usedPercent)) continue;
    const out = { label: String(w.title || k), used: Math.max(0, Math.min(1, w.usedPercent / 100)) };
    if (w.windowMinutes > 0) out.minutes = Math.round(w.windowMinutes);
    else out.id = /month/i.test(out.label) ? "month" : /week/i.test(out.label) ? "seven_day" : k;
    if (w.resetsAt) out.resets_at = w.resetsAt;
    windows.push(out);
  }
  console.log(JSON.stringify({ windows }));
} catch (e) {
  // One line, the reason: it is what smithy shows for the script.
  console.error(String(e?.message || e));
  process.exit(1);
}
