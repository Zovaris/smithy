// Shortcut labels follow the OS: the modifier glyphs on macOS (⌘K, ⌥⇧1), the modifier names
// elsewhere (Ctrl+K, Alt+Shift+1). The key handlers take Ctrl wherever they take ⌘, so "mod" is
// ⌘ on a Mac and Ctrl on Windows and Linux.
const GLYPH: Record<string, string> = { mod: "⌘", alt: "⌥", shift: "⇧", ctrl: "⌃" };
const NAME: Record<string, string> = { mod: "Ctrl", alt: "Alt", shift: "Shift", ctrl: "Ctrl" };

export const isMac = (platform: string) => /mac|iphone|ipad/i.test(platform);

const nav =
  typeof navigator === "undefined" ? undefined : (navigator as Navigator & { userAgentData?: { platform?: string } });
export const MAC = isMac(nav?.userAgentData?.platform || nav?.platform || "");

// keys("mod+K") is "⌘K" on a Mac and "Ctrl+K" elsewhere; the last part is the key itself.
export function keys(combo: string, mac = MAC): string {
  const p = combo.split("+"),
    key = p.pop()!;
  return p.map((m) => (mac ? GLYPH : NAME)[m]).join(mac ? "" : "+") + (mac || !p.length ? "" : "+") + key;
}
