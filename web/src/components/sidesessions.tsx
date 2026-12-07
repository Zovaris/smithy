import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { useRef, useState } from "preact/hooks";
import { archiveSession, useLive } from "../lib/live";
import { fails, notifyUndo } from "../lib/notify";
import { pref, setPref } from "../lib/prefs";
import { follow, href } from "../lib/router";
import { ago, filterSessions, place, projectGroups, type Sess } from "../lib/store";
import { short } from "../lib/shellbar";
import { at, useRows } from "../lib/virtual";
import { G } from "./glyphs";
import { I } from "./icons";
import { St } from "./ui";
import { Loading } from "./loading";
import "../enter.css";
import "./sidesessions.css";

type Head = { head: string; n: number };
type Entry = Head | Sess;
const isHead = (e: Entry): e is Head => "head" in e;

// SideSessions is the sidebar's session list: its heading with the count and the filter, then the
// projects (most recent first), each a folding heading over its sessions, running ones on top.
// A row is one line: the square status mark, the title and its age; archive shows at the row's
// end on hover. The archived ones are a flat list.
export default function SideSessions({ ss, cur, host }: { ss: Sess[]; cur: string; host: string }) {
  const [arch, setArch] = useState(false);
  const [q, setQ] = useState("");
  const [find, setFind] = useState(false);
  const [shut, setShut] = useState<string[]>(() => pref("side.shut", "").split("\n").filter(Boolean));
  const fold = (p: string) => {
    const next = shut.includes(p) ? shut.filter((x) => x !== p) : [...shut, p];
    setShut(next);
    setPref("side.shut", next.join("\n"));
  };
  const live = useLive();
  const synced = !!live.synced;
  // The list is unknown until the live channel replays it; once the channel gives up on its first
  // connection the rows stop shimmering and say so.
  const down = !synced && live.conn === "reconnecting";
  const all = ss.filter((s) => !s.archived === !arch);
  const shown = filterSessions(all, q);
  const archived = ss.length - ss.filter((s) => !s.archived).length;
  const row = (s: Sess) => (
    <div class="sessrow">
      <a class="sess" href={href({ name: "session", id: s.id })} onClick={(e) => follow(e, { name: "session", id: s.id })} aria-current={cur === s.id ? "page" : undefined}>
        <St s={s.status} />
        {s.fork_of && <span class="fk" title={"Forked from " + (ss.find((p) => p.id === s.fork_of)?.title ?? s.fork_of)}><G n="fork" /></span>}
        <span class="t" title={s.title}>{s.title}</span>
        <span class="age" title={[place(s) || "no project", ago(s.active || s.updated)].join(" · ")}>{short(ago(s.active || s.updated))}</span>
      </a>
      <IconButton className="arch" size="sm" icon={<I n="archive" sm />} title={s.archived ? "Unarchive" : "Archive"} label={(s.archived ? "Unarchive " : "Archive ") + s.title}
        onClick={() => archiveSession(s.id, !s.archived).then(() => { if (!s.archived) notifyUndo("Archived", () => void archiveSession(s.id, false).catch(fails("Could not undo the archive"))); }, fails(s.archived ? "Could not unarchive" : "Could not archive"))} />
    </div>
  );
  // The list as one run of entries (a project's heading, then its sessions), so a long one renders
  // the entries in view only. A filter opens every project.
  const entries: Entry[] = [];
  const opened = (k: string) => !!q.trim() || !shut.includes(k);
  if (arch) entries.push(...shown);
  else for (const g of projectGroups(shown)) {
    entries.push({ head: g.name, n: g.items.length });
    if (opened(g.name)) entries.push(...g.items);
  }
  const box = useRef<HTMLDivElement>(null);
  const scroller = { get current() { return box.current?.closest<HTMLElement>(".side-list") ?? null; } };
  const vr = useRows({ count: entries.length, scroller, list: box, estimate: (i) => (isHead(entries[i]) ? 34 : 33), key: (i) => { const e = entries[i]; return isHead(e) ? "h:" + e.head : e.id; }, overscan: 10, keep: [entries.findIndex((e) => !isHead(e) && e.id === cur)] });
  const entry = (e: Entry) => {
    if (!isHead(e)) return row(e);
    const open = opened(e.head);
    return (
      <button type="button" class="proj" aria-expanded={open} onClick={() => fold(e.head)} title={open ? "Fold " + e.head : "Open " + e.head}>
        <I n="chev" sm /><span class="pn">{e.head || "No project"}</span>
        <span class="mono">{e.n}</span>
      </button>
    );
  };
  return (
    <div class="grp">
      <h4>{arch ? "Archived" : "Sessions"}<span class="mono">{shown.length}</span><span class="sp" />
        {(!!archived || arch) && <Button variant="quiet" size="sm" className="lnk" aria-pressed={arch} onClick={() => setArch(!arch)}>{arch ? "Show active" : `Archived ${archived}`}</Button>}
        <IconButton className="sfilt" size="sm" icon={<G n="filter" />} label="Filter sessions" aria-pressed={find || !!q} onClick={() => (setFind(!find), find && setQ(""))} />
      </h4>
      {(find || q) && (
        <input class="sfind" type="search" aria-label="Filter sessions" placeholder="Filter sessions" value={q} onInput={(e) => setQ(e.currentTarget.value)} spellcheck={false}
          ref={(el) => void (find && el && !q && el.focus())} />
      )}
      {!shown.length && (synced || down || q.trim() || arch ? <p class="muted-empty">{q.trim() ? "No session matches." : arch ? "No archived sessions." : down ? `Can't reach ${host}. Trying again…` : "No sessions yet."}</p> : <Loading page={false} label="Reading sessions" />)}
      {vr.on ? (
        <div ref={box} role="list" aria-label="Sessions" style={`position:relative;height:${vr.size}px`}>
          {vr.items.map((r) => (
            <div key={r.key} role="listitem" aria-setsize={entries.length} aria-posinset={r.index + 1} data-index={r.index} ref={vr.v.measureElement}
              style={at(r, vr.v.options.scrollMargin)}>{entry(entries[r.index])}</div>
          ))}
        </div>
      ) : entries.map(entry)}
    </div>
  );
}
