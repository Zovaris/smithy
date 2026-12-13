import { describe, expect, it, vi } from "vitest";
import { desktopGlass, glassState, startGlass } from "./glass";

vi.stubGlobal(
  "MutationObserver",
  class {
    observe() {}
  },
);
vi.stubGlobal("matchMedia", () => ({ addEventListener() {} }));

describe("glass", () => {
  it("reads the shell's state, anything else as not offered", () => {
    expect(glassState({ supported: true, on: true, reduce: false, active: true })).toEqual({
      supported: true,
      on: true,
      reduce: false,
      active: true,
    });
    expect(glassState(null)).toEqual({ supported: false, on: false, reduce: false, active: false });
  });
  it("has no switch in a browser", () => {
    expect(desktopGlass({})).toBeNull();
  });
  it("drops the mark when the OS drew no material", async () => {
    const inv = vi.fn(async () => ({ supported: true, on: true, active: false }));
    const root = { dataset: { glass: "" } as Record<string, string> } as unknown as HTMLElement;
    await startGlass({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke: inv } } }, root, () => false);
    expect(root.dataset.glass).toBeUndefined();
    expect(inv).toHaveBeenCalledTimes(1);
  });
  it("matches the material to the page's mode", async () => {
    const inv = vi.fn(
      async (_c: string, _a?: Record<string, unknown>) => ({ supported: true, on: true, active: true }) as unknown,
    );
    const root = { dataset: { glass: "" } as Record<string, string> } as unknown as HTMLElement;
    await startGlass({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke: inv } } }, root, () => true);
    expect(root.dataset.glass).toBe("");
    expect(inv).toHaveBeenLastCalledWith("glass_theme", { dark: true });
  });
});
