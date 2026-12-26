// The row in the middle of the bar: your bots and the code sessions that move, each a tile with its
// face or its mark. One mark slides to the one you are looking at.
import { useLayoutEffect, useRef } from "preact/hooks";
import { Face, Harness, I, Pop } from "../kit/kit";
import { play } from "../kit/face";
import { still } from "../kit/move";
import { type BotNow, botAt, botChat, botPath, newsOf, useBots, useBotsNow } from "../lib/bots";
import { unreadBy } from "../lib/inbox";
import { keys } from "../lib/keys";
import type { Live } from "../lib/live";
import { useNews } from "../lib/news";
import { setPref } from "../lib/prefs";
import { go } from "../lib/router";
import type { Sess } from "../lib/store";
import { codes, List, look } from "./list";

const botLook = (b: BotNow) =>
  b.state === "working" ? "work" : b.state === "needs_you" ? "ask" : b.state === "off" ? "off" : "";
const word = (s: string) => (s === "ask" ? ", needs you" : s === "work" ? ", working" : s === "off" ? ", paused" : "");
/** botHref is where a bot's tile goes: the conversation you have with it, else the page to start one. */
export const botHref = (b: BotNow) => {
  const c = botChat(b);
  return c ? "#/s/" + encodeURIComponent(c.id) : "#" + botPath(b.name);
};

type P = {
  loc: string;
  s?: Sess;
  w: number;
  live: Live;
  pop: string;
  setPop: (p: string) => void;
  pin: boolean;
  setPin: (on: boolean) => void;
};
export function Dock({ loc, s, w, live, pop, setPop, pin, setPin }: P) {
  const ref = useRef<HTMLElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  const first = useRef(true);
  const was = useRef<string | undefined>(undefined);
  const all = useBotsNow();
  const { list, error } = useBots();
  const unread = unreadBy(useNews());
  const here = s?.bot || botAt(loc);
  // How many fit beside the two capsules at each width; the phone has them all, in a row that scrolls.
  const nB = w <= 720 ? 14 : w < 860 ? 1 : w < 960 ? 2 : w < 1080 ? 3 : w < 1240 ? 4 : w < 1640 ? 5 : 6;
  const nC = w <= 720 ? 0 : w < 1240 ? 1 : w < 1640 ? 2 : 3;
  // A bot keeps its place while you look at another: the order is by name past the ones that need you or work.
  const cut = all.slice(0, nB);
  const cur = all.find((b) => b.name === here);
  const bs = cur && !cut.includes(cur) ? [...cut.slice(0, -1), cur] : cut;
  const mine = codes(live.store);
  const top = mine.slice(0, nC);
  const cs = s && !s.bot && nC && !top.some((x) => x.id === s.id) ? [...top.slice(0, -1), s] : top;
  const hid = all.some((b) => !bs.includes(b) && b.state === "needs_you");
  useLayoutEffect(() => {
    const p = mark.current!;
    const t = ref.current!.querySelector<HTMLElement>('[aria-current="page"]');
    // On a phone the row scrolls: to who you went to, and back to its start, where those that need you
    // are, when you leave. Only then, or each thing that arrives would pull it from under a finger.
    const at = t?.dataset.tile ?? "";
    if (w <= 720 && at !== was.current) {
      const behavior = still() ? "auto" : "smooth";
      if (t) t.scrollIntoView({ inline: "center", block: "nearest", behavior });
      else ref.current!.scrollTo({ left: 0, behavior });
    }
    was.current = at;
    if (!t) {
      p.style.opacity = "0";
      first.current = true;
      return;
    }
    p.style.transition = first.current ? "opacity .2s" : "";
    first.current = false;
    Object.assign(p.style, {
      opacity: "1",
      width: t.offsetWidth + "px",
      height: t.offsetHeight + "px",
      transform: `translate(${t.offsetLeft}px,${t.offsetTop}px)`,
    });
  });
  const blink = (e: PointerEvent) =>
    play((e.currentTarget as HTMLElement).querySelector(".face:not(.busy)"), "blink", 200);
  return (
    <nav class={list || error ? "dock" : "dock wait"} ref={ref} aria-label="Bots and sessions">
      <span class="sel" ref={mark} />
      {bs.map((b) => {
        const st = botLook(b);
        const news = newsOf(b, unread);
        return (
          <a
            key={"b" + b.name}
            data-tile={b.name}
            class={`tile ${st}`}
            href={news.at && st !== "ask" ? "#/s/" + encodeURIComponent(news.at.id) : botHref(b)}
            aria-current={here === b.name ? "page" : undefined}
            aria-label={b.name + word(st) + (news.n ? `, ${news.n} new` : "")}
            onPointerEnter={blink}
          >
            <Face n={b.name} z={36} mood={st === "work" ? "busy" : st === "off" ? "off" : ""} />
            {news.n > 0 && (
              <b class="new" aria-hidden="true">
                {news.n > 9 ? "9+" : news.n}
              </b>
            )}
            <span class="cut">{b.name}</span>
          </a>
        );
      })}
      {all.length > bs.length && (
        <a
          class={`tile ${hid ? "ask" : ""}`}
          href="#/bots"
          aria-current={loc === "/bots" ? "page" : undefined}
          aria-label={hid ? `+${all.length - bs.length} all bots, one needs you` : undefined}
        >
          <span class="more">+{all.length - bs.length}</span> <span>all bots</span>
        </a>
      )}
      {w > 720 && (
        <>
          {all.length > 0 && <hr />}
          {cs.map((c) => (
            <a
              key={c.id}
              data-tile={c.id}
              class={`tile ${look(c)}`}
              href={"#/s/" + encodeURIComponent(c.id)}
              aria-current={s?.id === c.id ? "page" : undefined}
              aria-label={(c.title || "New session") + word(look(c))}
            >
              <Harness a={c.agent} z={36} state={look(c)} />
              <span class="cut">{c.title || "New session"}</span>
            </a>
          ))}
          <span class="an">
            <button
              type="button"
              class="tile"
              aria-expanded={pop === "code"}
              onClick={() => (pin ? setPin(false) : setPop(pop === "code" ? "" : "code"))}
            >
              <span class="more sq">
                <I n="terminal" />
              </span>
              <span>code {mine.length}</span>
            </button>
            <Pop open={pop === "code"} close={() => setPop("")} at="center" w={380}>
              <List
                cur={s?.id ?? ""}
                head={
                  <>
                    {w >= 1240 && (
                      <button
                        type="button"
                        class="btn g"
                        onClick={() => {
                          setPop("");
                          setPin(true);
                        }}
                      >
                        <I n="pin" z={15} />
                        Keep open
                      </button>
                    )}
                    <button
                      type="button"
                      class="ib"
                      aria-label="New session"
                      title={keys("alt+N")}
                      onClick={() => {
                        setPref("to", "code");
                        go({ name: "new" });
                      }}
                    >
                      <I n="plus" />
                    </button>
                  </>
                }
              />
            </Pop>
          </span>
        </>
      )}
    </nav>
  );
}
