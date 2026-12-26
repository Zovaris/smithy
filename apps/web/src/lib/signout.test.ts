import { afterEach, describe, expect, it, vi } from "vitest";
import { setTarget } from "./auth";

const turnOff = vi.fn(() => Promise.resolve("off"));
vi.mock("./push", () => ({ turnOff: () => turnOff() }));
import { signedBy, signOut } from "./signout";

afterEach(() => (setTarget({ base: "", token: "" }), vi.unstubAllGlobals(), vi.useRealTimers()));

describe("signOut", () => {
  it("stops this browser's notifications, then starts the page again", async () => {
    const reload = vi.fn();
    const dropped = vi.fn();
    vi.stubGlobal("localStorage", { removeItem: dropped });
    await signOut(reload);
    expect(dropped).toHaveBeenCalledWith("smithy.target");
    expect(turnOff).toHaveBeenCalledOnce();
    expect(reload).toHaveBeenCalledOnce();
  });
  it("does not wait for a daemon that never answers", async () => {
    vi.useFakeTimers();
    turnOff.mockReturnValueOnce(new Promise(() => {}));
    const reload = vi.fn();
    const p = signOut(reload);
    await vi.advanceTimersByTimeAsync(2000);
    await p;
    expect(reload).toHaveBeenCalledOnce();
  });
});

describe("signedBy", () => {
  it("offers to sign out only where this browser keeps a token", () => {
    expect(signedBy({})).toBe("login");
    setTarget({ base: "", token: "t" });
    expect(signedBy({})).toBe("token");
    const app = { __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke: async () => null } } };
    expect(signedBy({ ...app, __SMITHY_TARGET__: { base: "http://127.0.0.1:7478" } })).toBe("app");
    // The app found no daemon and was connected to a server by hand: leaving it has to be possible.
    expect(signedBy({ ...app, __SMITHY_TARGET__: { base: "" } })).toBe("token");
  });
});
