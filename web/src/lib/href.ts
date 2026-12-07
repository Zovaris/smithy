// External links: a URL from the daemon (a PR, a check, an issue, a saved server's data) opens only
// when it is http, https or mailto, in a new tab without access to this page. A javascript: or
// data: URL from a hostile server never becomes a link.

const SAFE = new Set(["http:", "https:", "mailto:"]);

// safeHref is u when it is an absolute http, https or mailto URL, else "".
export function safeHref(u: string | null | undefined): string {
  try {
    return u && SAFE.has(new URL(u.trim()).protocol) ? u.trim() : "";
  } catch {
    return "";
  }
}

// openExternal opens u in a new tab when safeHref lets it through; anything else does nothing.
export function openExternal(u: string | null | undefined): void {
  const h = safeHref(u);
  if (h) window.open(h, "_blank", "noopener,noreferrer");
}
