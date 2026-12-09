import { existsSync, readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const app = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const conf = JSON.parse(readFileSync(resolve(app, "src-tauri/tauri.conf.json"), "utf8"));

describe("tauri.conf.json paths", () => {
  it("beforeBuildCommand builds the web app that exists", () => {
    const prefix = /--prefix (\S+)/.exec(conf.build.beforeBuildCommand)?.[1];
    expect(prefix).toBeDefined();
    expect(existsSync(resolve(app, prefix!, "package.json"))).toBe(true);
  });

  it("frontendDist points inside that web app", () => {
    const web = resolve(app, /--prefix (\S+)/.exec(conf.build.beforeBuildCommand)![1]);
    expect(resolve(app, "src-tauri", conf.build.frontendDist).startsWith(web + "/")).toBe(true);
  });
});
