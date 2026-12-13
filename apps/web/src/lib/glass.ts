// The desktop shell's bench material (Settings > Appearance > Transparency). The shell builds a
// transparent window and says so in __SMITHY_SHELL__.glass; glass.css then tints the sidebar and
// the side panel over the OS material. A browser never has it.
type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;
type Win = {
  __SMITHY_SHELL__?: { glass?: unknown };
  __SMITHY_TRANSPORT__?: unknown;
  __TAURI__?: { core?: { invoke?: Invoke } };
};

export type GlassState = { supported: boolean; on: boolean; reduce: boolean; active: boolean };

// glassState reads the shell's reply; anything else is "not offered".
export function glassState(v: unknown): GlassState {
  const o = (v ?? {}) as Partial<Record<keyof GlassState, unknown>>;
  return { supported: o.supported === true, on: o.on === true, reduce: o.reduce === true, active: o.active === true };
}

const invoke = (w: Win): Invoke | null => (w.__SMITHY_TRANSPORT__ ? (w.__TAURI__?.core?.invoke ?? null) : null);

// desktopGlass is the switch, null in a browser.
export function desktopGlass(w: Win) {
  const inv = invoke(w);
  return (
    inv && { get: async () => glassState(await inv("glass_state")), set: (on: boolean) => inv("set_glass", { on }) }
  );
}

// startGlass runs once the page is marked data-glass: it drops the mark when the OS drew no
// material (Windows 10) and keeps the material's light or dark in step with the page's mode.
export async function startGlass(w: Win, root: HTMLElement, dark: () => boolean): Promise<void> {
  const inv = invoke(w);
  if (!inv) return;
  if (!glassState(await inv("glass_state")).active) {
    delete root.dataset.glass;
    return;
  }
  const sync = () => void inv("glass_theme", { dark: dark() });
  sync();
  new MutationObserver(sync).observe(root, { attributes: true, attributeFilter: ["data-mode"] });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", sync);
}

// The tint's opacity over the material (Settings > Appearance > Transparency): ui.transparency_level,
// 40..95 percent, also kept on this device so a daemon without the key still gets the choice; the
// daemon's row wins. Applied live as --t-bench-a, which glass.css mixes into --t-side.
export const LEVEL_DEFAULT = 75;
export const LEVEL_LOCAL = "smithy.transparency_level";
type Rows = { settings?: { key: string; value: string }[] } | null;
type Store = Pick<Storage, "getItem">;
const levelOk = (x: string | null | undefined) => !!x && /^\d+$/.test(x.trim()) && Number(x) >= 40 && Number(x) <= 95;
const local = (): (Store & Partial<Pick<Storage, "setItem">>) | null => {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
};

export function levelOf(s: Rows, store: Store | null = local()): number {
  const row = s?.settings?.find((r) => r.key === "ui.transparency_level")?.value;
  if (levelOk(row)) return Number(row);
  const kept = store?.getItem(LEVEL_LOCAL);
  return levelOk(kept) ? Number(kept) : LEVEL_DEFAULT;
}

// applyLevel tints the bench at v percent now and remembers it on this device.
export function applyLevel(v: number, root: HTMLElement = document.documentElement) {
  root.style.setProperty("--t-bench-a", v + "%");
  try {
    local()?.setItem?.(LEVEL_LOCAL, String(v));
  } catch {
    /* the daemon's copy still holds */
  }
}

// showGlass marks the page translucent (or not) after the switch, without a reload.
export function showGlass(on: boolean, root: HTMLElement = document.documentElement) {
  if (on) {
    root.dataset.glass = "";
    void import("./glassstart");
  } else delete root.dataset.glass;
}
