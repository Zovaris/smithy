// Light or dark: the system's until you pick one, then that choice (kept per browser). The root always
// says which in data-mode, so the styles have one thing to ask.
const KEY = "smithy.mode";

export type Mode = "light" | "dark";
const isMode = (m: unknown): m is Mode => m === "light" || m === "dark";

export const system = (): Mode =>
  typeof matchMedia === "function" && matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";

/** chosen is what you picked, "system" when you picked neither. */
export function chosen(): Mode | "system" {
  try {
    const m = localStorage.getItem(KEY);
    return isMode(m) ? m : "system";
  } catch {
    return "system";
  }
}

export function current(): Mode {
  const m = document.documentElement.dataset.mode;
  return isMode(m) ? m : system();
}

export function initTheme(): void {
  const q = new URLSearchParams(location.search).get("mode");
  const c = chosen();
  document.documentElement.dataset.mode = isMode(q) ? q : c === "system" ? system() : c;
  if (typeof matchMedia === "function")
    matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
      if (chosen() === "system" && !isMode(q)) document.documentElement.dataset.mode = system();
    });
}

export function setMode(m: Mode | "system"): void {
  document.documentElement.dataset.mode = m === "system" ? system() : m;
  try {
    if (m === "system") localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, m);
  } catch {
    /* the choice lasts for this page only */
  }
}

export function toggleTheme(): Mode {
  const next: Mode = current() === "dark" ? "light" : "dark";
  setMode(next);
  return next;
}

// Color themes are ui.theme, shared with the TUI through the daemon; each is a full palette, steel (the ember) the default.
export type ThemeName = "steel" | "frost" | "plum" | "moss" | "dune" | "dusk" | "rose" | "flexoki" | "tinta";
export const THEMES: { name: ThemeName; hint: string }[] = [
  { name: "steel", hint: "graphite with the ember accent (default)" },
  { name: "frost", hint: "blue slate with a teal accent" },
  { name: "plum", hint: "aubergine with a violet accent" },
  { name: "moss", hint: "forest green with a lime accent" },
  { name: "dune", hint: "warm sand with a saffron accent" },
  { name: "dusk", hint: "indigo night with a periwinkle accent" },
  { name: "rose", hint: "mauve with a pink accent" },
  { name: "flexoki", hint: "ink on paper with an orange accent" },
  { name: "tinta", hint: "sand graphite with a Prussian-blue ink" },
];

export function themeOf(s: { settings?: { key: string; value: string }[] } | null): ThemeName {
  const v = s?.settings?.find((r) => r.key === "ui.theme")?.value;
  return THEMES.find((t) => t.name === v)?.name ?? "steel";
}

export const accentOf = (n: ThemeName): string | undefined => (n === "steel" ? undefined : n);

// Each palette is its own stylesheet, fetched the first time its theme is picked.
const sheets = import.meta.glob("../theme/accents/*.css");

export function applyAccent(n: ThemeName): void {
  const a = accentOf(n);
  if (a) {
    void sheets[`../theme/accents/${a}.css`]?.();
    document.documentElement.dataset.accent = a;
  } else delete document.documentElement.dataset.accent;
}

// ui.reduce_motion true stills the web (data-still on the root) as it stills the TUI.
export function stillOf(s: { settings?: { key: string; value: string }[] } | null): void {
  document.documentElement.toggleAttribute(
    "data-still",
    s?.settings?.find((r) => r.key === "ui.reduce_motion")?.value === "true",
  );
}

type Api = (path: string, init?: RequestInit) => Promise<Response>;

export async function loadAccent(api: Api): Promise<ThemeName> {
  const r = await api("/v1/settings");
  const s = r.ok ? await r.json() : null;
  const n = themeOf(s);
  applyAccent(n);
  stillOf(s);
  return n;
}

export async function saveAccent(api: Api, n: ThemeName): Promise<void> {
  applyAccent(n);
  const r = await api("/v1/settings/ui.theme", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ value: n }),
  });
  if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error ?? "could not save ui.theme");
}
