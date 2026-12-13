// Images in the conversation: the ones you attached (the "Attached images:" block a message
// carries) and the ones the agent wrote or named. The daemon serves them from the session's
// folders only (GET /v1/sessions/{id}/image).
import { api } from "./auth";
import type { Tool } from "./store";

const ATTACHED = "\n\nAttached images:";
const REF = /(?:^|[\s(`'"[<])((?:\/|[\w.-]+\/)[^\s()`'"<>\]]*?\.(?:png|jpe?g|gif|webp))(?=$|[\s)`'".,;:\]>])/gi;

export function splitAttached(text: string): { text: string; images: string[] } {
  const i = text.lastIndexOf(ATTACHED);
  if (i < 0) return { text, images: [] };
  return {
    text: text.slice(0, i),
    images: text
      .slice(i + ATTACHED.length)
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean),
  };
}

// imageRefs is every image path text names, absolute or under dir, once each.
export function imageRefs(text: string, dir = ""): string[] {
  const out: string[] = [];
  for (const m of text.matchAll(REF)) {
    let p = m[1];
    if (!p.startsWith("/")) {
      if (!dir || p.split("/").includes("..")) continue;
      p = dir.replace(/\/$/, "") + "/" + p.replace(/^\.\//, "");
    }
    if (p.split("/").includes("..")) continue;
    if (!out.includes(p)) out.push(p);
  }
  return out;
}

export function toolImages(t: Pick<Tool, "name" | "args" | "output">, dir = ""): string[] {
  const args =
    t.args && typeof t.args === "object"
      ? Object.values(t.args as Record<string, unknown>)
          .filter((v) => typeof v === "string")
          .join(" ")
      : "";
  return imageRefs(args + " " + (t.output ?? ""), dir);
}

const cache = new Map<string, Promise<string>>();

// imageURL fetches an image with the daemon token (an <img> cannot send it) and gives a blob URL,
// cached for the page.
export function imageURL(sid: string, path: string): Promise<string> {
  const k = sid + "\n" + path;
  let p = cache.get(k);
  if (!p) {
    p = api(`/v1/sessions/${encodeURIComponent(sid)}/image?path=${encodeURIComponent(path)}`).then(async (r) => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`);
      return URL.createObjectURL(await r.blob());
    });
    p.catch(() => cache.delete(k));
    cache.set(k, p);
  }
  return p;
}

export const baseName = (p: string) => p.slice(p.lastIndexOf("/") + 1);
