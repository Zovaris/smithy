// You: what to call you, how to talk to you, which chat accounts are yours, and what smithy knows of the others.
import { useEffect, useState } from "preact/hooks";
import { TalkPick } from "../../features/you/talkpick";
import { Box, Btn, Row } from "../../kit/kit";
import { setSetting, type Settings } from "../../lib/actions";
import {
  accountsOf,
  type Field,
  FIELDS,
  languages,
  notMe,
  OWN_WAY,
  peopleOf,
  saveYou,
  TALKS,
  without,
  youOf,
} from "../../lib/you";
import { Mark } from "./channels";
import { Ask, failed, Pick, type Option, type Question, say, SRow, Txt } from "./parts";

const LANGS = languages();

export default function You({ st, saved }: { st: Settings; saved: () => unknown }) {
  const rows = st.settings;
  const [you, setYou] = useState(() => youOf(rows));
  const [q, setQ] = useState<Question | null>(null);
  useEffect(() => setYou(youOf(rows)), [rows]);
  const run = (p: Promise<unknown>, done = "") =>
    p.then(() => done && say(done), failed("Could not save it")).then(() => void saved());
  const save = (f: Field) => (v: string) => {
    setYou({ ...you, [f]: v });
    void run(saveYou({ [f]: v }), "Saved. It applies from your next message");
  };
  const lang: Option[] = [["", "The one I write in"], ...LANGS];
  if (you.language && !lang.some((l) => l[0] === you.language)) lang.push([you.language, you.language]);
  const accounts = accountsOf(rows);
  const people = peopleOf(rows);
  return (
    <>
      <Box t="About you">
        <SRow id="set-name" t="Your name" d="What smithy and your bots call you.">
          <Txt v={you.name} label="Your name" set={save("name")} />
        </SRow>
        <SRow id="set-work" t="What you work on" d="In a line or two, so that they guess better.">
          <Txt v={you.work} label="What you work on" set={save("work")} />
        </SRow>
        <SRow id="set-language" t="Answer me in" d="Code, commits and files keep their own language.">
          <Pick menu v={you.language} of={lang} label="Answer me in" set={save("language")} />
        </SRow>
      </Box>
      <Box t="How to talk to you">
        <div id="set-talk" class="you-talk">
          <TalkPick of={[OWN_WAY, ...TALKS]} v={you.talk} set={save("talk")} label="How to talk to you" />
        </div>
        <SRow t="In your own words" d="Such as: no jargon, tell me the risky part first.">
          <Txt v={you.words} label="In your own words" set={save("words")} />
        </SRow>
      </Box>
      <p class="set-none you-when">
        A change applies from your next message, also in conversations that are open. You can say it to any of them too:
        "call me Sam", "be shorter".
      </p>
      <Box t="People in your channels">
        <div id="set-people" class="you-people">
          {accounts.map((a) => (
            <Row
              key={a.id}
              lead={<Mark app={a.app.toLowerCase()} />}
              t={"You on " + a.app}
              d={a.user}
              right={<Btn on={() => void run(notMe(rows, a.id))}>Not me</Btn>}
            />
          ))}
          {people.map((p) => (
            <Row
              key={p.id}
              lead={<Mark app={p.app.toLowerCase()} />}
              t={p.name}
              d={[p.app, p.says].filter(Boolean).join(" · ")}
              right={
                <Btn
                  on={() =>
                    setQ({
                      t: `Forget ${p.name}?`,
                      d: "Bots stop using their name and how they like to be talked to. They can say it again.",
                      verb: "Forget",
                      yes: () => run(setSetting("people", without(rows, p.id))),
                    })
                  }
                >
                  Forget
                </Btn>
              }
            />
          ))}
          {!accounts.length && !people.length && (
            <SRow
              t="Nobody yet"
              d="In a chat channel each person has their own name and way of being talked to. They tell a bot, and it shows here."
            />
          )}
        </div>
      </Box>
      <Box t="Your data">
        <SRow
          id="set-forget"
          t="Forget me"
          d="All of this is in smithy's settings file, on the machine where it runs. It is sent only with your messages, to the models you use."
        >
          <Btn
            k="d"
            i="trash"
            off={!FIELDS.some((f) => you[f])}
            on={() =>
              setQ({
                t: "Forget what smithy knows of you?",
                d: "Your name, language, work and way of being talked to are deleted. What was already said stays in its conversations.",
                verb: "Forget me",
                yes: () => run(saveYou(Object.fromEntries(FIELDS.map((f) => [f, ""])))),
              })
            }
          >
            Forget me
          </Btn>
        </SRow>
      </Box>
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
