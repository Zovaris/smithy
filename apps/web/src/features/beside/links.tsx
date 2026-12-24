// The pull requests and tasks this session is about, and the sessions it comes from or goes on in.
import { useEffect, useState } from "preact/hooks";
import { Badge, Empty, Grp, Row } from "../../kit/kit";
import { safeHref } from "../../lib/href";
import { issueHint, type Links as L, loadLinks, prHint, prTone } from "../../lib/links";
import { href } from "../../lib/router";
import { agentName, type Sess, type Store } from "../../lib/store";
import { Pic } from "./about";

const words = (t: string) =>
  t
    .toLowerCase()
    .replaceAll(" · ", ", ")
    .replace(/^./, (c) => c.toUpperCase());
export function Links({ store, s }: { store: Store; s: Sess }) {
  const pushed = store.links?.[s.id];
  const [got, set] = useState<L>();
  const [err, setErr] = useState("");
  useEffect(() => {
    if (!pushed) loadLinks(s.id).then(set, (e) => setErr(String((e as Error).message ?? e)));
  }, []);
  const l = pushed ?? got;
  const at = (id?: string) => (id ? store.sessions[id] : undefined);
  const kin: [Sess | undefined, string, "up" | "fork" | "fwd"][] = [
    [at(s.parent), "It called this one", "up"],
    [at(s.fork_of), "This one is a copy of it", "fork"],
    [at(s.cut_from), "This one continued from it", "up"],
    ...Object.values(store.sessions)
      .filter((x) => x.fork_of === s.id)
      .map((x) => [x, "A copy of this one", "fork"] as [Sess, string, "fork"]),
    [at(s.cut_to), "It continues there", "fwd"],
  ];
  const family = kin.filter((x) => x[0]);
  const none = l && !l.prs?.length && !l.issues?.length;
  return (
    <>
      {none && !family.length && (
        <Empty i="link" t="Nothing linked yet" d="Name a task or a pull request in a message and it shows here." />
      )}
      {(err || l?.error) && <p class="nil">Could not read the links: {err || l?.error}</p>}
      {l && !none && (
        <Grp t="Linked">
          {l.prs?.map((p) => (
            <Row
              key={p.url}
              lead={<Pic n="merge" />}
              t={`${p.number} ${p.title}`}
              d={words(prHint(p))}
              href={safeHref(p.url)}
              right={
                <Badge k={{ done: "ok", fail: "fail", run: "" }[prTone(p)] as "ok"}>
                  {p.checks || p.state.toLowerCase()}
                </Badge>
              }
            />
          ))}
          {l.issues?.map((i) => (
            <Row
              key={i.url}
              lead={<Pic n="list" />}
              t={`${i.id} ${i.title}`}
              d={words(issueHint(i))}
              href={safeHref(i.url)}
            />
          ))}
        </Grp>
      )}
      {!!family.length && (
        <Grp t="Family">
          {family.map(([x, what, i]) => (
            <Row
              key={what + x!.id}
              lead={<Pic n={i} />}
              t={x!.title}
              d={`${what}, ${agentName(x!.agent)}`}
              href={href({ name: "session", id: x!.id })}
            />
          ))}
        </Grp>
      )}
    </>
  );
}
