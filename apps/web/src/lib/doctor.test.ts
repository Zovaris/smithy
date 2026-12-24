import { describe, expect, it } from "vitest";
import { commandOf, doctorRows, isBusy } from "./doctor";

describe("doctorRows", () => {
  it("puts failures and warnings first and keeps each fix with its check", () => {
    const rows = doctorRows([
      "something new",
      "ok git found",
      "warn no cheap model",
      "fix: smithy roster model add x",
      "FAIL gh missing",
      "",
    ]);
    expect(rows).toEqual([
      { level: "fail", text: "gh missing" },
      { level: "warn", text: "no cheap model", fix: "smithy roster model add x", cmd: "smithy roster model add x" },
      { level: "info", text: "something new" },
      { level: "ok", text: "git found" },
    ]);
  });
  it("says the services in words and leaves out its own title and verdict", () => {
    const rows = doctorRows([
      "daemon running pid 4242 port 7478",
      "auto off (sources github, max 50/day, hours any time, running 0; smithy auto on|off)",
      "tend watch (1 PRs; smithy tend off|watch|fix)",
      "tailscale not serving",
      "webhooks github on, linear off",
      "warden doctor",
      "not ready",
      "doctor: exit status 1",
    ]);
    expect(rows.map((r) => r.text)).toEqual([
      "Smithy runs in the background",
      "Serve is off",
      "Tend watches 1 pull request",
      "Not shared on Tailscale",
      "GitHub tells smithy at once",
    ]);
  });
});

describe("commandOf", () => {
  it("is only what can be pasted as it is", () => {
    expect(commandOf("gh auth login (or set GH_TOKEN)")).toBe("gh auth login");
    expect(commandOf("ask the user, then: smithy update 0.33.0")).toBe("smithy update 0.33.0");
    expect(commandOf("npx skills add Zovaris/smithy -g --skill tend")).toBe(
      "npx skills add Zovaris/smithy -g --skill tend",
    );
    for (const advice of [
      "install git (brew install git)",
      "smithy pool add <name> <harness>, then smithy pool login <name>",
      "smithy config set auto.agent <cli>",
      "optional: install one or set AGENT_CMD",
      "check permissions on /x",
    ])
      expect(commandOf(advice), advice).toBe("");
  });
});

describe("isBusy", () => {
  it("knows a doctor that another window started", () => {
    expect(isBusy(new Error("smithy doctor is already running; try again when it ends"))).toBe(true);
    expect(isBusy(new Error("Failed to fetch"))).toBe(false);
  });
});
