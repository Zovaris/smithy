// Who works for this session, who works elsewhere, what runs in the background, and the pull requests
// that are looked after by themselves.
import { useEffect, useState } from "preact/hooks";
import { Badge, Grp, I, Row, Seg, Who } from "../../kit/kit";
import { loadSettings } from "../../lib/actions";
import { agentRows, maxOf, resultLine, running, withKids } from "../../lib/agenttree";
import { safeHref } from "../../lib/href";
import { watch } from "../../lib/live";
import { fails } from "../../lib/notify";
import { href } from "../../lib/router";
import { setTend, type TendMode, useServices } from "../../lib/services";
import { usd } from "../../lib/stats";
import { agentName, place, type Sess, sessions, type Store } from "../../lib/store";
import { loadTend, MODES, type TendList, tendRows } from "../../lib/tend";
import { look } from "../../shell/list";
import Tasks from "../tasks/tasks";
import { Pic } from "./about";

/** family is every agent under the session id, however deep. */
export function family(st: Store, id: string): Sess[] {
  const all = Object.values(st.sessions);
  const keep = new Set([id]);
  for (let grew = true; grew;) {
    grew = false;
    for (const x of all)
      if (x.parent && keep.has(x.parent) && !keep.has(x.id)) {
        keep.add(x.id);
        grew = true;
      }
  }
  return all.filter((x) => x.id !== id && keep.has(x.id));
}
const live = (s: Sess) => s.status === "working" || s.status === "needs_you";

export function Team({ store, s }: { store: Store; s: Sess }) {
  const [shut, setShut] = useState(new Set<string>());
  const [max, setMax] = useState(0);
  useEffect(
    () =>
      void loadSettings().then(
        (x) => setMax(maxOf(x.settings)),
        () => {},
      ),
    [],
  );
  const all = sessions(store);
  const kids = family(store, s.id);
  const mine = new Set([s.id, ...kids.map((x) => x.id)]);
  const busy = all.filter((x) => live(x) && !mine.has(x.id));
  const tree = (l: Sess[]) =>
    agentRows(l, shut).map((r) =>
      r.kind === "agent" ? (
        <Agent key={r.s.id} store={store} x={r.s} deep={r.depth} />
      ) : (
        <Row
          key={r.key}
          lead={<Pic n={r.open ? "chev" : "fwd"} />}
          t={`${r.members.length} ${r.role}`}
          d={r.model}
          right={
            <span class="t3">
              {r.done} of {r.members.length} done
            </span>
          }
          on={() =>
            setShut((p) => {
              const n = new Set(p);
              if (!n.delete(r.key)) n.add(r.key);
              return n;
            })
          }
        />
      ),
    );
  return (
    <>
      <Grp t="Agents working for this one">
        {kids.length ? (
          tree(kids.map((x) => (x.parent === s.id ? { ...x, parent: undefined } : x)))
        ) : (
          <p class="nil">Nobody. The agents this session calls show here, each under who called it.</p>
        )}
      </Grp>
      {!!busy.length && (
        <Grp t="Working elsewhere" r={!!max && <span class="t3 bs-r">{`${running(all)} of ${max} at once`}</span>}>
          {tree(withKids(all, busy).filter((x) => !mine.has(x.id)))}
        </Grp>
      )}
      <Tasks session={s.id} />
      <Tend store={store} />
    </>
  );
}

function Agent({ store, x, deep }: { store: Store; x: Sess; deep: number }) {
  const said = x.parent && !live(x) ? resultLine(store, x.id) : "";
  const what = [x.role, agentName(x.agent), x.model].filter(Boolean).join(", ");
  return (
    <Row
      cls={deep ? "bs-d" + Math.min(deep, 4) : ""}
      lead={<Who bot={x.bot} agent={x.agent} z={deep ? 28 : 32} state={look(x)} />}
      t={x.bot || x.title}
      d={<span title={said || what}>{said || (live(x) && x.detail) || what || place(x)}</span>}
      href={href({ name: "session", id: x.id })}
      right={
        x.status === "needs_you" ? (
          <Badge k="wait">needs you</Badge>
        ) : x.status === "failed" ? (
          <Badge k="fail">failed</Badge>
        ) : (
          <span class="t3">
            {x.usage?.cost_usd != null ? usd(x.usage.cost_usd) : !live(x) && <I n="check" z={15} />}
          </span>
        )
      }
    />
  );
}

function Tend({ store }: { store: Store }) {
  const sv = useServices();
  const [l, set] = useState<TendList>();
  const [err, setErr] = useState("");
  useEffect(() => {
    const get = () =>
      loadTend().then(
        (x) => (set(x), setErr("")),
        (e) => setErr(String((e as Error).message ?? e)),
      );
    void get();
    return watch("tend", get);
  }, []);
  const mode = sv?.tend.mode ?? l?.mode ?? "off";
  const m = MODES.find((x) => x.id === mode);
  return (
    <Grp t="Pull requests">
      <div class="rw pd">
        If one fails
        <Seg
          v={m?.label ?? "Off"}
          of={MODES.map((x) => x.label)}
          set={(v) => {
            const to = MODES.find((x) => x.label === v)?.id as TendMode;
            setTend(to).catch(fails("Could not change it"));
          }}
        />
      </div>
      <p class="nil">{m?.title.replace(/^\w+: smithy/, "Smithy")}</p>
      {err && <p class="nil">Could not read the list: {err}</p>}
      {l &&
        tendRows(l).map((r) => {
          const x = r.session ? store.sessions[r.session] : undefined;
          return (
            <Row
              key={r.url}
              lead={<Pic n="merge" />}
              t={x?.title ?? r.from}
              d={`${r.label.replace("#", "")}, ${r.hint.replaceAll(" · ", ", ")}`}
              href={safeHref(r.url)}
              right={
                <Badge k={r.tone === "done" ? "ok" : r.tone === "fail" ? "fail" : ""}>
                  {r.status.replace("-", " ")}
                </Badge>
              }
            />
          );
        })}
    </Grp>
  );
}
