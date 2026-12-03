import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { useState } from "preact/hooks";
import { archiveSession, useLive } from "../lib/live";
import { notifyUndo } from "../lib/notify";
import { sidebarMode, usePref } from "../lib/prefs";
import { follow, href } from "../lib/router";
import { agentName, ago, filterSessions, groupSessions, place, type Sess } from "../lib/store";
import { I } from "./icons";
import { St } from "./ui";
import "../enter.css";

// SideSessions is the sidebar's session list: a filter once there are a few, the running ones,
// then the recent ones, each with its project and age under the title; or the archived ones.
export default function SideSessions({ ss, cur, host }: { ss: Sess[]; cur: string; host: string }) {
  const [arch, setArch] = useState(false);
  const [q, setQ] = useState("");
  const compact = sidebarMode(usePref("sidebar", "compact")) === "compact";
  const synced = !!useLive().synced;
  const all = ss.filter((s) => !s.archived === !arch);
  const shown = filterSessions(all, q);
  const archived = ss.length - ss.filter((s) => !s.archived).length;
  const g = groupSessions(shown);
  const row = (s: Sess) => (
    <div class="sessrow">
      <a class="sess" href={href({ name: "session", id: s.id })} onClick={(e) => follow(e, { name: "session", id: s.id })} aria-current={cur === s.id ? "page" : undefined}>
        <span class="t" title={s.title}>{s.title}</span>
        <span class="s"><St s={s.status} /><span class="age">{[place(s), compact || s.status === "done" || s.status === "failed" ? ago(s.active || s.updated) : agentName(s.agent)].filter(Boolean).join(" · ")}</span></span>
      </a>
      <IconButton className="arch" size="sm" icon={<I n="archive" sm />} title={s.archived ? "Unarchive" : "Archive"} label={(s.archived ? "Unarchive " : "Archive ") + s.title}
        onClick={() => archiveSession(s.id, !s.archived).then(() => { if (!s.archived) notifyUndo("Archived", () => void archiveSession(s.id, false).catch(() => {})); }, () => {})} />
    </div>
  );
  const sub = (label: string, list: Sess[]) => !!list.length && <>{!arch && !!g.running.length && <h5>{label}</h5>}{list.map(row)}</>;
  return (
    <div class="grp">
      <h4><I n="server" sm />{arch ? "Archived" : host}<span class="sp" /><span class="mono">{shown.length}</span>
        {(!!archived || arch) && <Button variant="quiet" size="sm" className="lnk" aria-pressed={arch} onClick={() => setArch(!arch)}>{arch ? "Show active" : `Archived ${archived}`}</Button>}
      </h4>
      {(all.length > 5 || q) && (
        <input class="sfind" type="search" aria-label="Filter sessions" placeholder="Filter sessions" value={q} onInput={(e) => setQ(e.currentTarget.value)} spellcheck={false} />
      )}
      {!shown.length && <p class="muted-empty">{q.trim() ? "No session matches." : arch ? "No archived sessions." : synced ? "No sessions yet." : "Reading sessions…"}</p>}
      {sub("Running", g.running)}
      {sub("Recent", g.recent)}
    </div>
  );
}
