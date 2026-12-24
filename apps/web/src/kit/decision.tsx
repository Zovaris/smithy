// A question that waits for you, on one line: who asks, what, and its answers. On a chat it is a
// panel over the composer (features/chat/ask); here it is answered when the answers are short.
import { useState } from "preact/hooks";
import { denyOnly, isAsk, option } from "../lib/askview";
import { decide } from "../lib/live";
import { notifyError, tell } from "../lib/notify";
import { origin, originLabel } from "../lib/origin";
import { ago, type Dec, place, primary, type Sess } from "../lib/store";
import { label, shortPR, split } from "../components/ui";
import { Btn, I, type Icon, Who } from "./kit";

/** kindIcon is what a question is about. */
export function kindIcon(d: Dec): Icon {
  if (d.id.startsWith("secret:")) return "key";
  if (d.id.startsWith("routine:")) return "clock";
  if (/^(guard|perm):/.test(d.id)) return "shield";
  // What it asks is its first line; the rest is what to know first.
  const q = d.question.split("\n")[0];
  if (/^create the bot/i.test(q)) return "bot";
  if (/\bmerge|integr|pull request/i.test(q)) return "merge";
  if (/\bcommit/i.test(q)) return "commit";
  if (/\bplan|spec\b/i.test(q)) return "layers";
  if (/\bschedule|routine|rutina|every (day|week)/i.test(q)) return "clock";
  return "chat";
}
/** answerIcon is an answer's icon, from what it does; the main one falls back to a check. */
export function answerIcon(o: string, main: boolean): Icon {
  if (/later|not yet|wait|hold|todav/i.test(o)) return "clock";
  if (/^(deny|no|reject|cancel|discard|drop|stop|leave|keep it|dejar)/i.test(o)) return "x";
  if (/merge|integr/i.test(o)) return "merge";
  if (/commit/i.test(o)) return "commit";
  if (/^(run|start|begin|empez)/i.test(o)) return "play";
  if (/always/i.test(o)) return "shield";
  if (/^(allow|yes|approve|accept|ok|s[ií])\b/i.test(o)) return "check";
  if (/change|edit|cambi/i.test(o) && !main) return "edit";
  return main ? "check" : "list";
}
/** short says whether a question can be answered on its line: a few short answers and nothing more to read. An open question is not: it wants words. */
export const short = (d: Dec) =>
  !d.multi &&
  !(d.free && isAsk(d)) &&
  !d.questions?.length &&
  d.options.length > 0 &&
  d.options.length <= 3 &&
  d.options.every((o) => o.length <= 22);

/** DecisionRow links a long question to its session; onOpen opens it where it is instead (the Decisions page). */
export function DecisionRow({
  d: whole,
  sessions,
  open,
  onOpen,
}: {
  d: Dec;
  sessions: Record<string, Sess>;
  open?: boolean;
  onOpen?: () => void;
}) {
  const d = denyOnly(whole);
  const [busy, setBusy] = useState("");
  const s = sessions[d.session];
  const from = origin(d, sessions);
  const { title, code } = split(d.question);
  const [head, ...rest] = title.split("\n").filter((l) => l.trim());
  const first = shortPR(head ?? "");
  const name = s?.bot || s?.title || (from ? originLabel(from) : "smithy");
  const more = [name, !s?.bot && s ? place(s) : "", code, ...rest.filter((l) => !/^https?:\S+$/.test(l.trim()))]
    .filter(Boolean)
    .join(" · ");
  const href = s ? "#/s/" + encodeURIComponent(s.id) : "#/decisions";
  const main = primary(d);
  const say = async (o: string) => {
    setBusy(o);
    const err = await decide(d.id, o).catch(String);
    setBusy("");
    if (err) return notifyError("Could not answer", err);
    tell({ k: "ok", bot: s?.bot, agent: s?.agent, tile: s?.bot || s?.id, t: option(label(o)).label, d: first });
  };
  const answers = [...d.options].sort((a, b) => Number(a === main) - Number(b === main));
  return (
    <div class="dec row1" data-decision={d.id}>
      <a class="em2" href={href} aria-label={"Open " + name}>
        <Who bot={s?.bot || (s ? undefined : "smithy")} agent={s?.agent} z={40} />
        <i>
          <I n={kindIcon(d)} z={12} />
        </i>
      </a>
      <a class="tx" href={href} title={ago(d.asked)}>
        <b>{first}</b>
        <span class="d">{more}</span>
      </a>
      <span class="rt">
        {short(d) ? (
          answers.map((o) => (
            <Btn
              key={o}
              k={o === main ? "p" : ""}
              i={answerIcon(o, o === main)}
              load={busy === o}
              off={!!busy && busy !== o}
              on={() => void say(o)}
            >
              {option(label(o)).label}
            </Btn>
          ))
        ) : onOpen ? (
          <button type="button" class="btn" aria-expanded={open} onClick={onOpen}>
            <I n={open ? "x" : "list"} z={16} />
            {open ? "Close" : d.options.length > 1 && !d.free ? `See the ${d.options.length} options` : "Answer"}
          </button>
        ) : (
          <a class="btn" href={href}>
            <I n="list" z={16} />
            {d.options.length > 1 && !d.free ? `See the ${d.options.length} options` : "Answer"}
          </a>
        )}
      </span>
    </div>
  );
}
