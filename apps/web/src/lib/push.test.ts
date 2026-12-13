import { describe, expect, it } from "vitest";
import { deviceName, keyBytes, supported } from "./push";

describe("push", () => {
  it("decodes a base64url VAPID key", () => {
    expect([...keyBytes("BP8_-w")]).toEqual([4, 255, 63, 251]);
    expect(keyBytes("A".repeat(87)).length).toBe(65);
  });
  it("names the device by browser and OS", () => {
    expect(
      deviceName(
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36",
      ),
    ).toBe("Chrome on macOS");
    expect(
      deviceName(
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
      ),
    ).toBe("Safari on macOS");
    expect(
      deviceName(
        "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 Version/18.1 Mobile/15E148 Safari/604.1",
      ),
    ).toBe("Safari on iOS");
    expect(deviceName("curl/8")).toBe("Browser");
  });
  it("needs a service worker, PushManager and Notification", () => {
    expect(supported({ nav: {} as Navigator, win: {} as typeof globalThis })).toBe(false);
    expect(
      supported({
        nav: { serviceWorker: {} } as unknown as Navigator,
        win: { PushManager: 1, Notification: 1 } as unknown as typeof globalThis,
      }),
    ).toBe(true);
  });
});
