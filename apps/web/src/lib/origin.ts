// origin names the session an ask or decision came from, for every place that shows it outside
// that session's own chat (Home, another session, /chill, the lists): its title, project and
// short id, and the id to open it. null in its own session or for a warden or workflow question.
import { projectName } from "./scope";

export type Origin = { id: string; title: string; project: string; short: string };

export const shortId = (id: string) => id.replace(/^s-/, "").slice(0, 8);

export function origin(
  d: { session: string },
  sessions: Record<string, { title?: string; dir?: string } | undefined>,
  here?: string,
): Origin | null {
  if (!d.session || d.session === here) return null;
  const s = sessions[d.session];
  return { id: d.session, title: s?.title ?? "", project: s?.dir ? projectName(s.dir) : "", short: shortId(d.session) };
}

export const originLabel = (o: Origin) => [o.title, o.project, o.short].filter(Boolean).join(" · ");
