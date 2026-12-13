import { afterEach, describe, expect, it, vi } from "vitest";
import { choice, setChoice } from "./mode";

function fake() {
  const root = { dataset: {} as Record<string, string> };
  const store = new Map<string, string>();
  vi.stubGlobal("document", { documentElement: root });
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => store.set(k, v),
    removeItem: (k: string) => store.delete(k),
  });
  return { root, store };
}

describe("mode choice", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("is system when the root has no data-mode", () => {
    fake();
    expect(choice()).toBe("system");
  });
  it("light and dark set data-mode and keep it in this browser", () => {
    const { root, store } = fake();
    setChoice("dark");
    expect(root.dataset.mode).toBe("dark");
    expect(store.get("smithy.mode")).toBe("dark");
    expect(choice()).toBe("dark");
  });
  it("system clears both, so the CSS follows prefers-color-scheme live", () => {
    const { root, store } = fake();
    setChoice("light");
    setChoice("system");
    expect(root.dataset.mode).toBeUndefined();
    expect(store.has("smithy.mode")).toBe(false);
    expect(choice()).toBe("system");
  });
});
