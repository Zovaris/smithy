// The one-version rule: this build runs exactly its daemon's version (daemon.SameVersion in Go).
// The app reads the daemon's version from GET /v1/hello on connect, and sends its own on every
// call (X-Smithy-Version), which the daemon answers with 426 when they differ.
import { transport } from "./transport";

declare const __SMITHY_VERSION__: string | undefined;

// APP_VERSION is tools/launcher/VERSION at build time; "dev" under vite dev and in tests.
export const APP_VERSION: string = typeof __SMITHY_VERSION__ === "string" ? __SMITHY_VERSION__ : "dev";
export const VERSION_HEADER = "X-Smithy-Version";
// VERSION_EVENT is dispatched on window when the daemon answers 426.
export const VERSION_EVENT = "smithy:version";

const bare = (v: string) => v.trim().replace(/^v/, "");
const dev = (v: string) => !v.trim() || v.trim() === "dev";

// sameVersion is the rule: the same major.minor.patch, or either side a dev build.
export const sameVersion = (a: string, b: string) => dev(a) || dev(b) || bare(a) === bare(b);

export type VersionSkew = { state: "version"; app: string; daemon: string };

// checkVersion reads the daemon's hello at base; a skew when its version is not this build's.
// A daemon that does not answer is left to the usual checks.
export async function checkVersion(base: string, app = APP_VERSION): Promise<VersionSkew | null> {
  const r = await transport()
    .fetch(base + "/v1/hello")
    .catch(() => null);
  if (!r?.ok) return null;
  const h = (await r.json().catch(() => ({}))) as { version?: string };
  const daemon = h.version ?? "";
  return sameVersion(app, daemon) ? null : { state: "version", app, daemon };
}
