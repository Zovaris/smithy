// What a failed read says: the page and the daemon's own words, never the daemon's words alone.
export const loadFailed = (what: string, err: string) => {
  const e = err.trim().replace(/\.$/, "");
  return `Could not load ${what}.` + (e ? ` The daemon answered: ${e}.` : "");
};

// unreachable is the line a failed "Add server" shows when no route answered; the raw error goes behind Details. Any other error (a wrong code, a duplicate) is its own message, so this is "" for it.
export function unreachable(join: string, raw: string) {
  if (!/no route|dial |lookup |timeout|refused|unreachable|no such host/i.test(raw)) return "";
  const host = /^https?:\/\//.test(join.trim())
    ? new URL(join.trim()).host
    : /^[\w.-]+(:\d+)?$/.test(join.trim())
      ? join.trim()
      : "";
  return `Could not reach ${host || "that server"}. Check the address, or run smithy remote on on that machine.`;
}
