// runSuggestion runs a command the agent proposed (a ```bash run block) once the user presses
// Run; only the lazy run card imports it, so it stays off the first load.
import { api } from "./auth";

export async function runSuggestion(sid: string, command: string): Promise<void> {
  const r = await api("/v1/sessions/" + encodeURIComponent(sid) + "/suggestion", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ command }),
  });
  if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || "HTTP " + r.status);
}
