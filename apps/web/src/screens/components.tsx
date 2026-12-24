// Components: every piece of the kit in each of its states, made from the kit itself, so it is what to
// look at before building a page. Nothing here reaches the daemon: answers and buttons only show themselves.
import type { ComponentChildren } from "preact";
import { useEffect, useState } from "preact/hooks";
import { DecisionRow } from "../kit/decision";
import {
  Badge,
  Box,
  Brand,
  Btn,
  Check,
  Dial,
  Dialog,
  Empty,
  Face,
  Fold,
  Grp,
  Harness,
  I,
  type Icon,
  Key,
  Menu,
  Page,
  Pop,
  Row,
  Search,
  Seg,
  Select,
  Switch,
} from "../kit/kit";
import { swap, toast } from "../kit/notices";
import { tell } from "../lib/notify";
import { type Kind, KINDS, play } from "../lib/sound";
import type { Dec, Sess } from "../lib/store";
import "./components.css";

const Pc = ({ t, d, w, children }: { t: string; d?: string; w?: boolean; children: ComponentChildren }) => (
  <section class={`pc ${w ? "w" : ""}`}>
    <h2>{t}</h2>
    {d && <p>{d}</p>}
    <div>{children}</div>
  </section>
);

const asked = new Date().toISOString();
const WHO: Record<string, Sess> = {
  "piece-1": { id: "piece-1", agent: "claude", bot: "reviewer", title: "", dir: "/shop", status: "needs_you" } as Sess,
  "piece-2": { id: "piece-2", agent: "codex", title: "Fix the timer", dir: "/shop", status: "needs_you" } as Sess,
};
const ASKS: Dec[] = [
  {
    id: "ask:piece-1",
    session: "piece-1",
    question: "Merge the confetti button?",
    options: ["Merge", "Not yet"],
    asked,
  },
  {
    id: "perm:piece-2/1",
    session: "piece-2",
    question: "Let the agent run npm install?",
    options: ["allow", "deny"],
    asked,
  },
  {
    id: "ask:piece-3",
    session: "piece-1",
    question: "Which of these do I fix now?",
    options: ["The name of the button for a screen reader", "The size of the button on a phone", "The colour"],
    multi: true,
    asked,
  },
];
const SOUND: Record<Kind, string> = { needs: "Needs you", done: "Finished", failed: "Failed", bot: "A bot writes" };

/** Still shows a piece that would act on something real: a click on it only says what was pressed. */
const Still = ({ children }: { children: ComponentChildren }) => (
  <div
    class="components-still"
    onClickCapture={(e) => {
      const b = (e.target as Element).closest("button, a");
      if (!b || b.matches('[role="checkbox"]')) return;
      e.preventDefault();
      e.stopPropagation();
      tell({
        k: "ok",
        t: `You chose ${b.textContent?.trim() || b.getAttribute("aria-label") || "it"}`,
        d: "Only here: nobody was asked",
      });
    }}
  >
    {children}
  </div>
);

const Said = ({ bot, icon, t, d }: { bot: string; icon: Icon; t: string; d: string }) => (
  <div class="hd">
    <span class="em2">
      <Face n={bot} z={40} />
      <i>
        <I n={icon} z={12} />
      </i>
    </span>
    <div class="tx">
      <b>{t}</b>
      <span class="d">{d}</span>
    </div>
  </div>
);
/** Cards are a decision as a chat shows it over the composer: with what to know first, and with several answers. */
function Cards() {
  const [on, set] = useState([true, true, false]);
  const n = on.filter(Boolean).length;
  return (
    <>
      <section class="dec card" aria-label="Merge the confetti button?">
        <Said bot="reviewer" icon="merge" t="Merge the confetti button?" d="shop, pull request 208" />
        <div class="facts">
          <span>
            <I n="check" z={14} />4 checks passed
          </span>
          <span>
            <I n="file" z={14} />2 files
          </span>
          <span class="components-diff">
            <em>+48</em>
            <s>−6</s>
          </span>
        </div>
        <div class="ans">
          <Btn k="p" i="merge">
            Merge
          </Btn>
          <Btn k="g" i="clock">
            Not yet
          </Btn>
        </div>
      </section>
      <section class="dec card" aria-label="Which of these do I fix now?">
        <Said bot="docs" icon="chat" t="Which of these do I fix now?" d="You can choose several" />
        <div class="rich">
          <div role="group" aria-label="Answers">
            {["The name of the button for a screen reader", "The size of the button on a phone", "The colour"].map(
              (t, i) => (
                <button
                  type="button"
                  class="ro"
                  role="checkbox"
                  aria-checked={on[i]}
                  onClick={() => set(on.map((x, j) => (j === i ? !x : x)))}
                >
                  <i>{on[i] && <I n="check" z={13} />}</i>
                  <span class="tx">
                    <b>{t}</b>
                  </span>
                </button>
              ),
            )}
          </div>
        </div>
        <div class="ans">
          <Btn k="p" i="check" off={!n}>
            {`Send ${n || ""}`.trim()}
          </Btn>
          <Btn k="g" i="clock">
            Later
          </Btn>
        </div>
      </section>
    </>
  );
}

/** useMode shows the whole app in light or dark while this page is open, and keeps your choice as it was. */
function useMode(): [string, (m: string) => void] {
  const root = document.documentElement;
  const [m, set] = useState(
    () => root.dataset.mode ?? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"),
  );
  useEffect(() => {
    const was = root.dataset.mode;
    return () => {
      if (was) root.dataset.mode = was;
      else delete root.dataset.mode;
    };
  }, []);
  return [m, (x) => ((root.dataset.mode = x), set(x))];
}

export default function Components() {
  const [mode, setMode] = useMode();
  const [load, setLoad] = useState(false);
  const [ck, setCk] = useState([true, false]);
  const [one, setOne] = useState(0);
  const [model, setModel] = useState("Opus 5.6");
  const [dlg, setDlg] = useState("");
  const [pop, setPop] = useState(false);
  const [fold, setFold] = useState(true);
  const [q, setQ] = useState("");
  const [open, setOpen] = useState(true);
  const busy = () => {
    const id = toast({ k: "load", t: "Installing Codex", ms: 0 });
    setTimeout(() => swap(id, { k: "ok", t: "Codex is ready", ms: 5200 }), 2200);
  };
  return (
    <Page
      t="Components"
      tools={
        <Seg v={mode === "dark" ? "Dark" : "Light"} of={["Light", "Dark"]} set={(x) => setMode(x.toLowerCase())} />
      }
    >
      <div class="pieces">
        <p class="why">
          Every page is made of these pieces. They follow the theme, work with the keyboard and on a phone, and hold
          still for whoever asked for less motion.
        </p>
        <Pc
          t="Decisions"
          d="Who asks, what for, and each answer with its icon. One with long answers, or several, opens in the chat."
          w
        >
          <Still>
            {ASKS.map((d) => (
              <DecisionRow key={d.id} d={d} sessions={WHO} />
            ))}
          </Still>
        </Pc>
        <Pc t="Decisions in a chat" d="Over the composer, with what to know first, or with several answers." w>
          <Still>
            <Cards />
          </Still>
        </Pc>
        <Pc t="Notices" d="They come out of whoever sends them, and wait while the pointer is on them." w>
          <div class="fl">
            <Btn i="check" on={() => tell({ k: "ok", bot: "docs", t: "docs finished", d: "The README is up to date" })}>
              A bot finished
            </Btn>
            <Btn
              i="bell"
              on={() => tell({ k: "news", bot: "reviewer", t: "reviewer needs you", d: "Merge the confetti button?" })}
            >
              Needs you
            </Btn>
            <Btn i="warn" on={() => tell({ k: "fail", t: "The checks failed", d: "Pull request 208, 1 of 6" })}>
              Something failed
            </Btn>
            <Btn i="undo" on={() => tell({ k: "ok", icon: "archive", t: "Session archived", act: ["Undo", () => {}] })}>
              With undo
            </Btn>
            <Btn i="turn" on={busy}>
              In progress
            </Btn>
          </div>
        </Pc>
        <Pc t="Buttons" d="One main action at most in each place.">
          <div class="fl">
            <Btn k="p" i="check">
              Main
            </Btn>
            <Btn i="edit">Normal</Btn>
            <Btn k="g" i="clock">
              Quiet
            </Btn>
            <Btn k="d" i="trash">
              Delete
            </Btn>
          </div>
          <div class="fl">
            <Btn
              i="down"
              load={load}
              on={() => {
                setLoad(true);
                setTimeout(() => setLoad(false), 1600);
              }}
            >
              {load ? "Installing" : "Try me"}
            </Btn>
            <Btn off i="check">
              Not available
            </Btn>
            <Btn i="turn" label="Again" />
          </div>
          <div class="fl">
            <Btn s i="plus">
              Small
            </Btn>
            <Btn s i="turn" label="Again, small" />
          </div>
        </Pc>
        <Pc t="Choices">
          <div class="fl">
            <Seg v="Folded" of={["Hidden", "Folded", "Open"]} />
            <Switch on label="A switch that is on" />
            <Switch on={false} label="A switch that is off" />
          </div>
          <div class="fl">
            <Select
              v={model}
              set={setModel}
              label="Model"
              of={[
                ["Opus 5.6", "Thinks the most"],
                ["Sonnet 5.6", "Good for most work"],
                ["Haiku 5.5", "The quickest"],
              ]}
            />
            <Menu
              of={[
                ["edit", "Rename", () => {}],
                ["archive", "Archive", () => {}],
                ["trash", "Delete", () => {}, true],
              ]}
            />
            <span class="an">
              <Btn i="info" on={() => setPop(!pop)}>
                Pop
              </Btn>
              <Pop open={pop} close={() => setPop(false)} at="center" w={240}>
                <p class="components-pop">It opens over the page and closes with a click outside.</p>
              </Pop>
            </span>
          </div>
          <div class="fl">
            {["Decisions", "Merges"].map((x, i) => (
              <Check key={x} on={ck[i]} set={() => setCk(ck.map((c, j) => (j === i ? !c : c)))}>
                {x}
              </Check>
            ))}
            {["One", "Other"].map((x, i) => (
              <Check key={x} one on={one === i} set={() => setOne(i)}>
                {x}
              </Check>
            ))}
          </div>
        </Pc>
        <Pc t="Writing">
          <label class="lab">
            Name
            <input class="inp" placeholder="reviewer" />
          </label>
          <label class="lab bad">
            Address
            <input class="inp" value="forge" aria-invalid="true" />
            <small>Start it with https://</small>
          </label>
          <Search v={q} set={setQ} />
        </Pc>
        <Pc t="Windows">
          <div class="fl">
            <Btn i="edit" on={() => setDlg("name")}>
              Open a window
            </Btn>
            <Btn k="d" i="trash" on={() => setDlg("gone")}>
              Ask before deleting
            </Btn>
          </div>
          <p class="t3">
            They close with <Key>Esc</Key> or a click outside.
          </p>
          <div>
            <Btn i="list" on={() => setFold(!fold)}>
              {fold ? "Fold" : "Unfold"}
            </Btn>
            <Fold open={fold}>
              <p class="components-fold">What is inside opens and closes with its height.</p>
            </Fold>
          </div>
        </Pc>
        <Pc t="States">
          <div class="fl">
            <Badge>default</Badge>
            <Badge k="ok">live</Badge>
            <Badge k="wait">needs you</Badge>
            <Badge k="fail">failed</Badge>
            <Badge k="ember">working</Badge>
          </div>
          <div class="fl ctr">
            <Dial v={40}>
              <Harness a="claude" z={20} />
            </Dial>
            <Dial v={80}>
              <Harness a="codex" z={20} />
            </Dial>
            <Dial v={95}>
              <Harness a="opencode" z={20} />
            </Dial>
            <i class="spin" />
          </div>
          <div class="sk1">
            <i />
            <i />
            <i />
          </div>
        </Pc>
        <Pc t="Who" d="A bot has a face. A session has the mark of its agent.">
          <div class="fl ctr">
            <Face n="docs" z={52} />
            <Face n="docs" z={52} mood="busy" />
            <Face n="docs" z={52} mood="glad" />
            <Face n="docs" z={52} mood="off" />
          </div>
          <div class="fl ctr">
            <Harness a="claude" z={44} />
            <Harness a="claude" z={44} state="work" />
            <Harness a="codex" z={44} state="fail" />
            <Brand n="github" z={24} />
            <Brand n="unknown" z={24} />
          </div>
        </Pc>
        <Pc t="Lists" d="A row that opens something, one with its own action, and one that comes and goes.">
          <Box t="A box" r={<span class="t3">{open ? 3 : 2} rows</span>}>
            <Row
              lead={<Face n="ideas" z={38} />}
              t="ideas"
              d="Studies an idea before anyone builds it"
              right={<span class="t3">34 min</span>}
              on={() => setOpen(!open)}
            />
            <Row
              lead={
                <span class="ic">
                  <I n="folder" />
                </span>
              }
              t="shop"
              d="~/code/shop"
              right={
                <Btn s i={open ? "x" : "plus"} on={() => setOpen(!open)}>
                  {open ? "Take one away" : "Bring one"}
                </Btn>
              }
            />
            {open && (
              <Row
                lead={
                  <span class="ic warn">
                    <I n="warn" />
                  </span>
                }
                t="One that needs a look"
                d="It folds when it leaves"
              />
            )}
          </Box>
          <Grp t="A group, inside a panel">
            <Row t="Branch" right={<span class="t3">main</span>} />
            <Row t="Checks" right={<Badge k="ok">passed</Badge>} />
          </Grp>
        </Pc>
        <Pc t="Nothing here yet" d="It says what the page will hold, and gives one thing to do.">
          <Empty n="ideas" t="Nothing waits on you" d="When a bot needs you, it shows here.">
            <Btn i="plus">New bot</Btn>
          </Empty>
          <Empty i="warn" t="Could not load the list" d="The daemon did not answer." />
        </Pc>
        <Pc t="Sounds" d="One family: the same bar of iron, struck in four ways. Settings has the switch for each." w>
          <div class="fl">
            {KINDS.map((k) => (
              <Btn key={k} i="sound" on={() => play(k)}>
                {SOUND[k]}
              </Btn>
            ))}
          </div>
        </Pc>
      </div>
      <Dialog
        open={dlg === "name"}
        close={() => setDlg("")}
        t="Rename the session"
        foot={
          <>
            <Btn k="g" on={() => setDlg("")}>
              Cancel
            </Btn>
            <Btn k="p" i="check" on={() => setDlg("")}>
              Save
            </Btn>
          </>
        }
      >
        <label class="lab">
          Name
          <input class="inp" value="Confetti button" />
        </label>
      </Dialog>
      <Dialog
        open={dlg === "gone"}
        close={() => setDlg("")}
        t="Delete the bot release?"
        w={420}
        foot={
          <>
            <Btn k="g" on={() => setDlg("")}>
              Keep it
            </Btn>
            <Btn k="d" i="trash" on={() => setDlg("")}>
              Delete
            </Btn>
          </>
        }
      >
        <p>Its conversations stay in Sessions. Its 2 routines stop.</p>
      </Dialog>
    </Page>
  );
}
