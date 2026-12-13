import { describe, expect, it } from "vitest";
import { imageRefs, splitAttached, toolImages } from "./images";

describe("images", () => {
  it("takes the attached block off a message", () => {
    expect(splitAttached("look at this\n\nAttached images:\n/a/paste-1.png\n/b/x.jpg")).toEqual({
      text: "look at this",
      images: ["/a/paste-1.png", "/b/x.jpg"],
    });
    expect(splitAttached("plain")).toEqual({ text: "plain", images: [] });
  });

  it("finds absolute image paths in text, once each, in order", () => {
    const t =
      "Saved the chart to /tmp/out/chart.png and ![logo](/repo/logo.webp). See `/tmp/out/chart.png` again; not /etc/passwd or a.png or https://x.dev/a.png";
    expect(imageRefs(t)).toEqual(["/tmp/out/chart.png", "/repo/logo.webp"]);
  });

  it("resolves paths relative to the session folder", () => {
    expect(imageRefs("wrote out/plot.PNG", "/repo")).toEqual(["/repo/out/plot.PNG"]);
    expect(imageRefs("wrote ../up.png", "/repo")).toEqual([]);
  });

  it("finds images a tool wrote or read", () => {
    expect(toolImages({ name: "Write", args: { file_path: "/r/gen.png" }, output: "ok" }, "/r")).toEqual([
      "/r/gen.png",
    ]);
    expect(toolImages({ name: "Bash", args: { command: "ls" }, output: "made /r/a.gif\n" }, "/r")).toEqual([
      "/r/a.gif",
    ]);
  });
});
