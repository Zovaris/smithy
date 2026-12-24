// The conversations of a bot, beside one of them.
import { useState } from "preact/hooks";
import { Badge, Btn, Empty, Grp, I, type Icon, Row } from "../../kit/kit";
import { type BotNow, newTopic, talkPlace, talkTitle } from "../../lib/bots";
import { href } from "../../lib/router";
import { ageShort } from "../../lib/sesslist";
import type { Sess } from "../../lib/store";

export const Pic = ({ n }: { n: Icon }) => (
  <span class="ic s">
    <I n={n} z={16} />
  </span>
);
const to = (id: string) => href({ name: "session", id });

const icon = (s: Sess): Icon =>
  s.parent ? "bot" : s.routine ? "clock" : s.channel && s.channel !== "web" ? "chat" : "home";
export function Talks({ b, cur }: { b: BotNow; cur: string }) {
  const [all, setAll] = useState(false);
  const asks = (x: Sess) => b.asks.some((d) => d.session === x.id);
  const now = b.talks.filter((x) => asks(x) || x.status === "working" || x.id === cur);
  const old = b.talks.filter((x) => !now.includes(x));
  const row = (x: Sess) => (
    <Row
      key={x.id}
      cls={x.id === cur ? "cur" : ""}
      lead={<Pic n={icon(x)} />}
      t={talkTitle(x)}
      d={talkPlace(x, b).replace(/^./, (c) => c.toUpperCase())}
      href={to(x.id)}
      right={
        asks(x) ? (
          <Badge k="wait">needs you</Badge>
        ) : (
          <span class="t3">{x.status === "working" ? "now" : ageShort(x.updated)}</span>
        )
      }
    />
  );
  return (
    <>
      <Grp
        t="Open"
        r={
          <Btn s k="g" i="plus" on={() => (location.hash = "#" + newTopic(b.name))}>
            New topic
          </Btn>
        }
      >
        {now.map(row)}
      </Grp>
      {old.length ? (
        <Grp t="Earlier">
          {old.slice(0, all ? undefined : 12).map(row)}
          {old.length > 12 && !all && (
            <Btn s k="g" on={() => setAll(true)}>
              Show all {old.length}
            </Btn>
          )}
        </Grp>
      ) : (
        !now.length && (
          <Empty i="chat" t="No talks yet" d="Every conversation with it shows here, wherever it happens." />
        )
      )}
    </>
  );
}
