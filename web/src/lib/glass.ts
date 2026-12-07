// The desktop shell's bench material (Settings > Appearance > Transparency). The shell builds a
// transparent window and says so in __SMITHY_SHELL__.glass; glass.css then tints the sidebar and
// the side panel over the OS material. A browser never has it.
type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;
type Win = { __SMITHY_SHELL__?: { glass?: unknown }; __SMITHY_TRANSPORT__?: unknown; __TAURI__?: { core?: { invoke?: Invoke } } };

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
  return inv && { get: async () => glassState(await inv("glass_state")), set: (on: boolean) => inv("set_glass", { on }) };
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
