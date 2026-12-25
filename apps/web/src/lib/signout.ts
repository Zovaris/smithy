// Signing this browser out (Settings > Devices): it stops getting notifications, forgets its token in
// every tab, and the page starts again at "Not signed in". The daemon keeps its token; a paired
// device's own token is ended for good by revoking the device.
import { forget, getTarget } from "./auth";
import { turnOff } from "./push";
import { desktopShell } from "./servers";
import { TARGET } from "./target";

// signedBy is what lets this page in: a token this browser remembers, a Tailscale login (nothing to
// forget here), or the desktop app, which reads its machine's own (one connected by hand keeps a token).
export function signedBy(
  w: Parameters<typeof desktopShell>[0] & { __SMITHY_TARGET__?: { base?: string } },
): "token" | "login" | "app" {
  if (desktopShell(w) && w.__SMITHY_TARGET__?.base) return "app";
  return getTarget().token ? "token" : "login";
}

export async function signOut(reload = () => location.reload()): Promise<void> {
  forget();
  try {
    localStorage.removeItem(TARGET);
  } catch {
    /* no storage: nothing was kept */
  }
  // The page still holds its token for this last call; a daemon that does not answer does not hold it up.
  await Promise.race([turnOff().catch(() => {}), new Promise((ok) => setTimeout(ok, 2000))]);
  reload();
}
