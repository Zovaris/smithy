// doctorRows turns `smithy doctor` lines into rows: "ok", "warn" and "fail" lead a check, a
// "fix: …" line belongs to the check above it, anything else is a plain info line. Failures come
// first, then warnings, then info and ok lines, each in the doctor's order.
export type DoctorLevel = "fail" | "warn" | "info" | "ok";
export type DoctorRow = { level: DoctorLevel; text: string; fix?: string };

const RANK: Record<DoctorLevel, number> = { fail: 0, warn: 1, info: 2, ok: 3 };

export function doctorRows(lines: string[]): DoctorRow[] {
  const rows: DoctorRow[] = [];
  for (const l of lines) {
    const m = /^(ok|warn|fail|error)\s+(.*)$/.exec(l);
    if (/^fix:\s*/.test(l) && rows.length) {
      const last = rows[rows.length - 1];
      last.fix = (last.fix ? last.fix + "\n" : "") + l.replace(/^fix:\s*/, "");
    } else if (m) rows.push({ level: m[1] === "error" ? "fail" : (m[1] as DoctorLevel), text: m[2] });
    else if (l.trim()) rows.push({ level: "info", text: l });
  }
  return rows
    .map((r, i) => ({ r, i }))
    .sort((a, b) => RANK[a.r.level] - RANK[b.r.level] || a.i - b.i)
    .map((x) => x.r);
}
