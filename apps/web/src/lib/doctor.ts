// doctorRows turns `smithy doctor` lines into rows: "ok", "warn" and "FAIL" lead a check, a
// "fix: …" line belongs to the check above it, the services come as sentences and anything else is
// a plain info line. Failures come first, then warnings, then info and ok lines, each in the
// doctor's order.
export type DoctorLevel = "fail" | "warn" | "info" | "ok";
/** cmd is the fix when it is a command that can be run as it is written. */
export type DoctorRow = { level: DoctorLevel; text: string; fix?: string; cmd?: string };

const RANK: Record<DoctorLevel, number> = { fail: 0, warn: 1, info: 2, ok: 3 };
// The report's own title, verdict and exit code: the page says them better.
const FRAME = /^(warden doctor|ready|not ready|doctor: exit status \d+)$/;

const SERVICE: Record<string, (v: string) => string> = {
  daemon: (v) => (v === "stopped" ? "Smithy does not run in the background" : "Smithy runs in the background"),
  auto: (v) => (v.startsWith("on") ? "Serve is on: it starts work without you" : "Serve is off"),
  tend: (v) => {
    const n = Number(/\((\d+) PRs/.exec(v)?.[1] ?? 0);
    if (v.startsWith("off")) return "Tend is off";
    return `Tend ${v.startsWith("fix") ? "fixes" : "watches"} ${n || "no"} pull ${n === 1 ? "request" : "requests"}`;
  },
  tailscale: (v) => {
    const at = /^serving (\S+)/.exec(v)?.[1];
    return at ? `Your devices on Tailscale open it at ${at}` : "Not shared on Tailscale";
  },
  webhooks: (v) => {
    const on = [v.includes("github on") && "GitHub", v.includes("linear on") && "Linear"].filter(Boolean);
    return on.length
      ? `${on.join(" and ")} ${on.length > 1 ? "tell" : "tells"} smithy at once`
      : "No webhooks: smithy asks GitHub and Linear itself";
  },
};
const service = (l: string) => {
  const m =
    /^(daemon (?=running|stopped)|auto (?=on|off)|tend (?=off|watch|fix)|tailscale (?=serving|not)|webhooks (?=github))(.*)$/.exec(
      l,
    );
  return m ? SERVICE[m[1].trim()](m[2]) : l;
};

/** commandOf is a fix that can be pasted in a terminal, without the words around it; "" for advice. */
export function commandOf(fix: string): string {
  const c = fix.replace(/^ask the user, then:\s*/, "").replace(/\s\([^)]*\)$/, "");
  return /^(smithy|npx|npm|brew|gh|curl)\s/.test(c) && !/[<>]|,\s|\sor\s|\sthen\s/.test(c) ? c : "";
}

export function doctorRows(lines: string[]): DoctorRow[] {
  const rows: DoctorRow[] = [];
  for (const l of lines) {
    const m = /^(ok|warn|fail|error)\s+(.*)$/i.exec(l);
    if (/^fix:\s*/.test(l) && rows.length) {
      const last = rows[rows.length - 1];
      const fix = l.replace(/^fix:\s*/, "");
      const cmd = commandOf(fix);
      last.fix = (last.fix ? last.fix + "\n" : "") + (cmd || fix);
      if (cmd) last.cmd ??= cmd;
    } else if (m) {
      const level = m[1].toLowerCase();
      rows.push({ level: level === "error" ? "fail" : (level as DoctorLevel), text: m[2] });
    } else if (l.trim() && !FRAME.test(l)) rows.push({ level: "info", text: service(l) });
  }
  return rows
    .map((r, i) => ({ r, i }))
    .sort((a, b) => RANK[a.r.level] - RANK[b.r.level] || a.i - b.i)
    .map((x) => x.r);
}

/** isBusy tells a doctor that already runs, for another window, from one that failed. */
export const isBusy = (e: unknown) => /already running/.test(String((e as Error)?.message ?? e));
