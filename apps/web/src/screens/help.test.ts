import { describe, expect, it } from "vitest";
import { help } from "./settingsparts";

describe("setting help", () => {
  it("says what a switch does when it is on, in one sentence", () => {
    expect(
      help(
        "true shows the open sessions as tabs under the chat header; false puts an agents chip in the header (tab, /agents)",
        true,
      ),
    ).toBe("Shows the open sessions as tabs under the chat header.");
    expect(
      help(
        "false skips the short dither-and-flame animation when smithy opens; it never plays without a terminal",
        true,
      ),
    ).toBe("Plays the short dither-and-flame animation when smithy opens.");
    expect(help("false: driven CLIs don't get smithy's own MCP server (smithy mcp); /skills toggles it", true)).toBe(
      "Gives driven CLIs smithy's own MCP server.",
    );
  });
  it("writes other settings as a sentence", () => {
    expect(help("where task lists live: repo, local or board", false)).toBe(
      "Where task lists live: repo, local or board.",
    );
    expect(help("how long the daemon stays (5m)", false)).toBe("How long the daemon stays (5m)");
    expect(help("true: the daemon also listens on the socket", true)).toBe(
      "True: the daemon also listens on the socket.",
    );
    expect(help("", false)).toBe("");
  });
});
