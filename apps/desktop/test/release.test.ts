import { describe, expect, it } from "vitest";
// @ts-expect-error a plain script, no types
import { latest } from "../scripts/release.mjs";

describe("latest.json", () => {
  it("lists each platform's updater bundle with its signature", () => {
    const files = ["smithy-desktop-darwin-aarch64.app.tar.gz", "smithy-desktop-darwin-aarch64.dmg", "smithy-desktop-linux-x86_64.AppImage", "smithy-desktop-linux-x86_64.deb", "smithy-desktop-windows-x86_64.setup.exe", "smithy-desktop-windows-x86_64.msi"];
    const sigs = { "smithy-desktop-darwin-aarch64.app.tar.gz.sig": "S1\n", "smithy-desktop-linux-x86_64.AppImage.sig": "S2", "smithy-desktop-windows-x86_64.msi.sig": "S4" };
    expect(latest(files, sigs, "0.30.0", "Zovaris/smithy", "D")).toEqual({
      version: "0.30.0",
      notes: "smithy 0.30.0",
      pub_date: "D",
      platforms: {
        "darwin-aarch64": { signature: "S1", url: "https://github.com/Zovaris/smithy/releases/download/v0.30.0/smithy-desktop-darwin-aarch64.app.tar.gz" },
        "linux-x86_64": { signature: "S2", url: "https://github.com/Zovaris/smithy/releases/download/v0.30.0/smithy-desktop-linux-x86_64.AppImage" },
      },
    });
  });
});
