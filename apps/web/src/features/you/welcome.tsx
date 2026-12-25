// The first time: smithy asks who you are before the home (docs/design/web.md, Pages). Three questions, each
// saved as you go on and each one you can skip; it never comes back, on this device or another.
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { Btn, Face, Select } from "../../kit/kit";
import { play } from "../../kit/face";
import { enter, keep, still } from "../../kit/move";
import { tell } from "../../lib/notify";
import { asked, languages, saveYou, TALKS } from "../../lib/you";
import { firstTime, opening } from "../chat/opening";
import { TalkPick } from "./talkpick";
import "./you.css";

const AS_I_WRITE = "The language I write in";
const LANGS = languages();
const STEPS = 3;

export default function Welcome({ done }: { done: () => void }) {
  const [at, setAt] = useState(0);
  const [name, setName] = useState("");
  const [talk, setTalk] = useState("");
  const [words, setWords] = useState("");
  const [work, setWork] = useState("");
  const [lang, setLang] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const root = useRef<HTMLDivElement>(null);
  const from = useRef(0);
  const saved = useRef(new Set<string>()); // what this run saved: emptied later, it is forgotten

  const face = () => root.current?.querySelector<SVGElement>(".hero .face");
  const look = (x: number, y: number) => {
    face()?.style.setProperty("--lx", String(x));
    face()?.style.setProperty("--ly", String(y));
  };
  useLayoutEffect(() => {
    const el = root.current!;
    if (from.current === at) {
      if (firstTime()) opening(el);
      else enter(el, 0, 10);
    } else {
      const x = at > from.current ? 26 : -26;
      el.querySelectorAll("[data-step]").forEach((e, i) => enter(e, x, 0, i * 45, 340));
      play(face(), "blink");
    }
    from.current = at;
    look(0, at ? 5 : 3);
    // On a phone the keyboard waits for a tap: it would cover the question.
    if (matchMedia("(pointer: fine)").matches)
      el.querySelector<HTMLElement>("input, textarea, [role=radio][tabindex='0']")?.focus({ preventScroll: true });
  }, [at]);

  const end = async () => {
    await asked().catch(() => {}); // it asks again next time, which is better than not letting you in
    keep("hero", root.current?.querySelector('[data-fly="hero"]'));
    if (name.trim())
      tell({
        k: "ok",
        bot: "smithy",
        t: "Nice to meet you, " + name.trim(),
        d: "It applies from your next message. Change it in Settings, under You.",
        ms: 7000,
      });
    done();
  };
  const step = [{ name }, { talk, words }, { work, language: lang }][at];
  const news = Object.entries(step).filter(([f, v]) => v.trim() || saved.current.has(f));
  const given = news.length > 0;
  const go = () => (at + 1 < STEPS ? setAt(at + 1) : end());
  const next = async () => {
    if (busy) return;
    setBusy(true);
    setErr("");
    try {
      await saveYou(Object.fromEntries(news));
      for (const [f] of news) saved.current.add(f);
      await go();
    } catch (e) {
      setErr(String((e as Error)?.message ?? e).replace(/^./, (c) => c.toUpperCase()));
    }
    setBusy(false);
  };
  const enterKey = (e: KeyboardEvent) => {
    if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
    // Enter on a way of talking takes it, and again goes on.
    if ((e.target as HTMLElement).getAttribute("aria-checked") === "false") return;
    e.preventDefault();
    void next();
  };
  const pick = (v: string) => {
    setTalk(v === talk ? "" : v);
    if (v !== talk && !still()) play(face(), v === "challenge" ? "wink" : v === "warm" ? "hop" : "blink");
  };

  const Q = [
    {
      t: "What should I call you?",
      d: "I am smithy. Three short questions, and you can skip any of them.",
      el: (
        <input
          class="inp big"
          aria-label="Your name"
          placeholder="Your name"
          autocomplete="given-name"
          enterkeyhint="next"
          maxLength={60}
          value={name}
          onInput={(e) => {
            setName(e.currentTarget.value);
            look(Math.min(6, e.currentTarget.value.length * 0.9 - 6), 5);
          }}
          onKeyDown={enterKey}
        />
      ),
    },
    {
      t: name.trim() ? `How should I talk to you, ${name.trim()}?` : "How should I talk to you?",
      d: "One answer, four ways of saying it. It changes how I talk, not what I can do.",
      el: (
        <>
          <div class="wel-w" data-step onKeyDown={enterKey}>
            <TalkPick of={TALKS} v={talk} set={pick} label="How to talk to you" />
          </div>
          <input
            class="inp more"
            data-step
            aria-label="In your own words"
            placeholder="Or in your own words: no jargon"
            enterkeyhint="next"
            maxLength={300}
            value={words}
            onInput={(e) => setWords(e.currentTarget.value)}
            onKeyDown={enterKey}
          />
        </>
      ),
    },
    {
      t: "What do you work on?",
      d: "In a line or two, so that I guess better.",
      el: (
        <>
          <textarea
            class="inp what"
            data-step
            rows={2}
            aria-label="What you work on"
            placeholder="A mobile game, the payments of a shop, my thesis"
            enterkeyhint="done"
            maxLength={300}
            value={work}
            onInput={(e) => setWork(e.currentTarget.value)}
            onKeyDown={enterKey}
          />
          <div class="lang" data-step>
            Answer me in
            <Select
              v={LANGS.find((l) => l[0] === lang)?.[1] ?? AS_I_WRITE}
              label="Answer me in"
              of={[AS_I_WRITE, ...LANGS.map((l) => l[1])]}
              set={(x) => setLang(LANGS.find((l) => l[1] === x)?.[0] ?? "")}
            />
          </div>
        </>
      ),
    },
  ][at];

  return (
    <div class="scroll" data-scroll="h">
      <div class="col home met" ref={root} role="region" aria-label="Before you start">
        <span class="hero">
          <Face n="smithy" z={96} fly="hero" cls="in" mood={talk === "warm" && at === 1 ? "glad" : ""} />
        </span>
        <div class="wel" key={at}>
          <h1 data-step aria-live="polite">
            {Q.t}
          </h1>
          <p data-step>{Q.d}</p>
          {Q.el}
          {err && (
            <p class="wel-err" role="alert">
              {err}
            </p>
          )}
        </div>
        <div class="wel-go">
          {at > 0 && (
            <Btn k="g" i="back" off={busy} on={() => setAt(at - 1)}>
              Back
            </Btn>
          )}
          <Btn k="g" off={busy} on={() => void go()}>
            Skip
          </Btn>
          <Btn k="p" i={at + 1 < STEPS ? "fwd" : "check"} off={!given} load={busy} on={() => void next()}>
            {at + 1 < STEPS ? "Continue" : "Done"}
          </Btn>
        </div>
        <div class="wel-foot">
          <span class="wel-dots" role="img" aria-label={`Question ${at + 1} of ${STEPS}`} style={{ "--at": at }}>
            <i />
            <i />
            <i />
            <i />
          </span>
          <span>Kept where smithy runs, and sent only with your messages to the models you use.</span>
        </div>
      </div>
    </div>
  );
}
