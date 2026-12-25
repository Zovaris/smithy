// Apps: what smithy works with by itself, and hundreds more through Composio, with who may use each.
import { useEffect, useRef, useState } from "preact/hooks";
import { Badge, Box, Brand, Btn, Check, Dialog, Empty, Face, I, Menu, Page, Row, Search, Switch } from "../kit/kit";
import { Confirm } from "../components/pick";
import { swap, toast, untoast } from "../kit/notices";
import { removeKey, setKey } from "../lib/actions";
import { openExternal } from "../lib/href";
import { fails, tell, why } from "../lib/notify";
import {
  type AppInfo,
  type AppList,
  type AppUse,
  changeApp,
  connectApp,
  disconnectApp,
  findApps,
  loadApps,
  signedIn,
  whoUses,
} from "../lib/reach";
import { plural } from "../lib/text";
import { Tabs, useLoad, Wait } from "./reachparts";

const KEYS = "https://dashboard.composio.dev/~/project/settings/api-keys";
const setups = (slug: string, personal?: boolean) =>
  "https://dashboard.composio.dev/~/" + (personal ? "org/connect/apps/" + slug : "project/auth-configs");
/** about is what an app is for; a personal key gets no such text, so then how much it can do. */
const about = (a: AppInfo) => a.about || (a.tools ? plural(a.tools, "action", "actions") : "");
const NATIVE: [string, string][] = [
  ["GitHub", "#/settings/doctor"],
  ["Linear", "#/settings/keys"],
  ["Discord", "#/settings/channels"],
  ["Slack", "#/settings/channels"],
  ["Telegram", "#/settings/channels"],
];
const TINT: Record<string, string> = {
  gmail: "#EA4335",
  googlecalendar: "#4285F4",
  googledrive: "#1FA463",
  googlesheets: "#0F9D58",
  figma: "#A259FF",
  stripe: "#635BFF",
  sentry: "#7B51C9",
  hubspot: "#FF7A59",
  airtable: "#FCB400",
  jira: "#2684FF",
};
const FAN = ["gmail", "googlecalendar", "notion", "googlesheets", "figma"];

const Mark = ({ n, z = 42 }: { n: string; z?: number }) => (
  <span class="apx" style={{ "--c": TINT[n] ?? "var(--t-text-2)", width: z, height: z }}>
    <Brand n={n} z={z * 0.46} />
  </span>
);

const POLL = 2500;
const GIVE_UP = 10 * 60_000;
// One sign-in per app at a time. It goes on when you leave the page: you are on another tab meanwhile.
const waiting = new Set<string>();
/** connect opens the app's sign-in and says when it is done. */
async function connect(a: AppInfo, done: () => void): Promise<void> {
  if (waiting.has(a.slug)) return;
  waiting.add(a.slug);
  const id = toast({ k: "load", t: `Asking for ${a.name}'s sign-in`, ms: 0 });
  try {
    const { url, account } = await connectApp(a.slug);
    openExternal(url);
    swap(id, {
      k: "load",
      t: `Waiting for ${a.name}`,
      d: "Sign in on the tab that opened",
      act: ["Open it", () => openExternal(url)],
      ms: 0,
    });
    for (const end = Date.now() + GIVE_UP; Date.now() < end;) {
      await new Promise((r) => setTimeout(r, POLL));
      // One answer that does not come is not the end of the sign-in.
      const s = await signedIn(a.slug, account).catch(() => null);
      if (s?.state === "connected") {
        swap(id, {
          k: "ok",
          t: `${a.name} is connected`,
          d: "Now choose who may use it",
          act: [
            "Choose",
            () => ((location.hash = "#/apps"), dispatchEvent(new CustomEvent("smithy:app", { detail: a.slug }))),
          ],
          ms: 12_000,
        });
        return done();
      }
      if (s?.state === "broken") throw new Error(s.why || "The app did not accept the sign-in.");
    }
    untoast(id);
    tell({ k: "warn", t: `${a.name} is not connected`, d: "Nobody signed in for 10 minutes", ms: 9000 });
  } catch (e) {
    swap(id, { k: "fail", t: `Could not connect ${a.name}`, d: why(e), ms: 9000 });
  } finally {
    waiting.delete(a.slug);
    done();
  }
}

function Key({ open, close, done }: { open: boolean; close: () => void; done: () => void }) {
  const [key, setK] = useState("");
  const [busy, setBusy] = useState(false);
  const save = () => {
    setBusy(true);
    setKey("composio", key.trim())
      .then(() => (setK(""), close(), done()), fails("Could not keep the key"))
      .finally(() => setBusy(false));
  };
  return (
    <Dialog
      open={open}
      close={close}
      t="Your Composio key"
      foot={
        <>
          <Btn i="out" on={() => openExternal(KEYS)}>
            Get one
          </Btn>
          <Btn k="p" i="check" off={!key.trim()} load={busy} on={save}>
            Save
          </Btn>
        </>
      }
    >
      <label class="lab">
        Key
        <input
          class="inp"
          type="password"
          autocomplete="off"
          spellcheck={false}
          value={key}
          onInput={(e) => setK(e.currentTarget.value)}
          onKeyDown={(e) => e.key === "Enter" && key.trim() && save()}
        />
      </label>
      <p class="t3">
        The key of a project in Composio, or your personal one (it starts with ck_). Both work the same here, but only
        with a project's key does Composio say which actions just read.
      </p>
      <p class="t3">It is kept encrypted on this machine with your other keys. No agent, page or log gets to see it.</p>
    </Dialog>
  );
}

function Who({
  app,
  bots,
  personal,
  close,
  done,
}: {
  app?: AppInfo;
  bots: string[];
  personal?: boolean;
  close: () => void;
  done: () => void;
}) {
  const [u, set] = useState<AppUse>();
  const [busy, setBusy] = useState(false);
  const last = useRef(app);
  if (app) last.current = app;
  const a = last.current;
  useEffect(() => set(app?.use && { ...app.use }), [app]);
  const save = () => {
    setBusy(true);
    changeApp(a!.slug, u!)
      .then((x) => {
        const w = whoUses(x);
        tell({ k: "ok", t: w ? `${a!.name} is open to ${w}` : `Nobody can use ${a!.name}` });
        close();
        done();
      }, fails("Could not save who may use it"))
      .finally(() => setBusy(false));
  };
  const flip = (b: string) =>
    u && set({ ...u, bots: u.bots.includes(b) ? u.bots.filter((x) => x !== b) : [...u.bots, b] });
  return (
    <Dialog
      open={!!app}
      close={close}
      t={a?.name ?? ""}
      w={540}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="check" load={busy} on={save}>
            Save
          </Btn>
        </>
      }
    >
      {u && (
        <>
          <div class="lab">
            Which bots may use it
            <Check on={u.all_bots} set={() => set({ ...u, all_bots: !u.all_bots })}>
              Every bot, also the ones you make later
            </Check>
            {!u.all_bots && (
              <div class="whos">
                {bots.map((b) => (
                  <button type="button" key={b} aria-pressed={u.bots.includes(b)} onClick={() => flip(b)}>
                    <Face n={b} z={42} />
                    <span class="cut">{b}</span>
                  </button>
                ))}
              </div>
            )}
          </div>
          <div class="lab">
            <span class="rw">
              Coding sessions may use it too
              <Switch on={u.sessions} set={(sessions) => set({ ...u, sessions })} label="Coding sessions may use it" />
            </span>
            <span class="rw">
              Ask me before it changes something
              <Switch on={u.ask} set={(ask) => set({ ...u, ask })} label="Ask me before it changes something" />
            </span>
            <span class="reach-ask">
              {u.ask && personal
                ? "With a personal key Composio does not say which actions only read, so smithy asks you about each one, with what it is about to send. Answer “always allow” to the ones you trust. Without an answer in 10 minutes it does not run."
                : u.ask
                  ? "smithy asks you about each action that Composio does not mark as only reading, with what it is about to send. Without an answer in 10 minutes it does not run."
                  : "Whoever may use it can also write, send and delete there without asking you."}
            </span>
          </div>
          {u.ask && !!u.always?.length && (
            <div class="lab">
              Runs without asking
              {u.always.map((x) => (
                <span class="rw" key={x}>
                  <code class="cut">{x}</code>
                  <Btn k="g" i="x" on={() => set({ ...u, always: u.always!.filter((y) => y !== x) })}>
                    Ask again
                  </Btn>
                </span>
              ))}
            </div>
          )}
        </>
      )}
    </Dialog>
  );
}

function More({ q, has, personal, reload }: { q: string; has: Set<string>; personal?: boolean; reload: () => void }) {
  const [l, setL] = useState<AppInfo[]>();
  const [next, setNext] = useState("");
  const [total, setTotal] = useState(0);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const turn = useRef(0);
  const load = (cursor = "") => {
    const t = ++turn.current;
    setBusy(true);
    findApps(q, cursor)
      .then(
        (p) => {
          if (t !== turn.current) return;
          setL((old) => (cursor ? [...(old ?? []), ...p.apps] : p.apps));
          setNext(p.next ?? "");
          setTotal(p.total);
          setErr("");
        },
        (e) => t === turn.current && setErr(why(e)),
      )
      .finally(() => t === turn.current && setBusy(false));
  };
  useEffect(() => {
    const id = setTimeout(load, q ? 250 : 0);
    return () => clearTimeout(id);
  }, [q]);
  const shown = (l ?? []).filter((a) => !has.has(a.slug));
  return (
    <Box t="More apps" r={total > 0 && <span class="t3">{total.toLocaleString()} in Composio</span>}>
      {err || !l ? (
        <Wait what="the apps of Composio" err={err} again={() => load()} />
      ) : (
        <>
          <div class="shelf">
            {shown.map((a) => (
              <button
                type="button"
                key={a.slug}
                onClick={() => (a.setup ? openExternal(setups(a.slug, personal)) : void connect(a, reload))}
                title={a.setup ? "Make its sign-in in Composio first" : undefined}
              >
                <Mark n={a.slug} />
                <span class="tx">
                  <b>{a.name}</b>
                  <span class="d">{a.setup ? "Needs setup in Composio" : about(a)}</span>
                </span>
                <span class="pl">
                  <I n={a.setup ? "out" : "plus"} z={17} />
                </span>
              </button>
            ))}
          </div>
          {!shown.length && <p class="nil">No app matches.</p>}
          {next && (
            <div class="reach-more">
              <Btn i="chev" load={busy} on={() => load(next)}>
                Show more
              </Btn>
            </div>
          )}
        </>
      )}
    </Box>
  );
}

const Native = ({ q = "" }: { q?: string }) => {
  const l = NATIVE.filter(([n]) => n.toLowerCase().includes(q));
  return l.length ? (
    <Box t="Already built in" r={<span class="t3">They do not need Composio</span>}>
      <div class="inn reach-native">
        {l.map(([n, href]) => (
          <a key={n} href={href} aria-label={`Set up ${n}`}>
            {n === "Slack" ? <I n="hash" z={16} /> : <Brand n={n} z={16} />}
            {n}
          </a>
        ))}
      </div>
    </Box>
  ) : null;
};

function Connected({
  d,
  q,
  pick,
  reload,
}: {
  d: AppList;
  q: string;
  pick: (slug: string) => void;
  reload: () => void;
}) {
  const [gone, setGone] = useState<AppInfo>();
  const [busy, setBusy] = useState(false);
  const last = useRef(gone);
  if (gone) last.current = gone;
  const l = d.apps.filter((a) => a.name.toLowerCase().includes(q));
  const drop = () => {
    const a = gone!;
    setBusy(true);
    disconnectApp(a.slug)
      .then(() => tell({ k: "ok", t: `${a.name} is disconnected` }), fails(`Could not disconnect ${a.name}`))
      .finally(() => (setBusy(false), setGone(undefined), reload()));
  };
  return (
    <>
      {l.length > 0 && (
        <Box t="Connected" r={<span class="t3">Nobody can use an app until you choose who</span>}>
          {l.map((a) => {
            const u = a.use!;
            const bots = u.all_bots ? d.bots : u.bots;
            const nobody = !whoUses(u);
            return (
              <Row
                key={a.slug}
                lead={<Mark n={a.slug} />}
                t={a.name}
                d={nobody ? about(a) : `Open to ${whoUses(u)}${u.ask ? ", asks before it changes something" : ""}`}
                on={() => (a.state === "connected" ? pick(a.slug) : void connect(a, reload))}
                right={
                  <>
                    {a.state === "waiting" ? (
                      <Badge k="wait">sign-in not finished</Badge>
                    ) : a.state === "broken" ? (
                      <Badge k="fail">sign in again</Badge>
                    ) : nobody ? (
                      <Badge k="wait">nobody uses it</Badge>
                    ) : (
                      <span class="stack">
                        {bots.slice(0, 4).map((b) => (
                          <Face key={b} n={b} z={26} />
                        ))}
                      </span>
                    )}
                    <Menu
                      label={`More about ${a.name}`}
                      of={[
                        ["users", "Who may use it", () => pick(a.slug)],
                        ["turn", "Sign in again", () => void connect(a, reload)],
                        ["off", "Disconnect", () => setGone(a), true],
                      ]}
                    />
                  </>
                }
              />
            );
          })}
        </Box>
      )}
      <Dialog
        open={!!gone}
        close={() => setGone(undefined)}
        t={`Disconnect ${last.current?.name ?? ""}?`}
        w={420}
        foot={
          <>
            <Btn k="g" on={() => setGone(undefined)}>
              Keep it
            </Btn>
            <Btn k="d" i="off" load={busy} on={drop}>
              Disconnect
            </Btn>
          </>
        }
      >
        <p>
          Your bots stop using it now, and Composio deletes the sign-in
          {!d.personal && " and takes back what the app granted"}. To use it again you sign in again.
        </p>
      </Dialog>
    </>
  );
}

export default function Apps() {
  const { data, err, again } = useLoad(loadApps);
  const [q, setQ] = useState("");
  const [key, setK] = useState(false);
  const [open, setOpen] = useState("");
  const [drop, setDrop] = useState(false);
  useEffect(() => {
    const on = (e: Event) => void again().then(() => setOpen((e as CustomEvent<string>).detail));
    addEventListener("smithy:app", on);
    return () => removeEventListener("smithy:app", on);
  }, []);
  const find = q.trim().toLowerCase();
  const app = data?.apps.find((a) => a.slug === open);
  const badKey = /did not accept the key/.test(data?.error ?? "");
  const forget = () =>
    void removeKey("composio").then(
      () => (tell({ k: "ok", t: "The key was removed", d: "The apps stay connected in Composio" }), void again()),
      fails("Could not remove the key"),
    );
  return (
    <Page
      t="Apps"
      tools={
        <>
          {data?.key && !data.error && <Search v={q} set={setQ} label="Search apps" />}
          <Tabs at="apps" />
        </>
      }
    >
      {!data ? (
        <Wait what="the apps" err={err} again={again} />
      ) : !data.key ? (
        <>
          <Native />
          <div class="intro">
            <div class="fan">
              {FAN.map((n) => (
                <Mark n={n} z={52} />
              ))}
            </div>
            <h2>Let your bots use your apps</h2>
            <p>
              Mail, calendar, documents and hundreds more, through Composio. You choose which bot may use each one and
              whether it asks you first.
            </p>
            <ul>
              <li>
                <I n="key" z={16} />
                You need a key from Composio: your personal one or that of a project.
              </li>
              <li>
                <I n="shield" z={16} />
                Composio, not smithy, keeps the sign-in of each app and sees each call.
              </li>
              <li>
                <I n="lock" z={16} />
                Nobody can use an app until you choose who.
              </li>
            </ul>
            <div class="na">
              <Btn k="p" i="key" on={() => setK(true)}>
                Add the key
              </Btn>
              <Btn i="out" on={() => openExternal(KEYS)}>
                Get one
              </Btn>
            </div>
          </div>
        </>
      ) : (
        <>
          <Native q={find} />
          {!data.error && <Connected d={data} q={find} pick={setOpen} reload={again} />}
          {data.error ? (
            <Empty
              i="warn"
              t={badKey ? "This key does not work here" : "Composio did not answer as it should"}
              d={data.error}
            >
              <Btn k={badKey ? "p" : ""} i="key" on={() => setK(true)}>
                Change the key
              </Btn>
              {badKey ? (
                <Btn i="out" on={() => openExternal(KEYS)}>
                  Get one
                </Btn>
              ) : (
                <Btn i="turn" on={again}>
                  Try again
                </Btn>
              )}
              {!data.env && (
                <Btn k="g" i="trash" on={() => setDrop(true)}>
                  Remove
                </Btn>
              )}
            </Empty>
          ) : (
            <More
              key={data.key}
              q={find}
              has={new Set(data.apps.map((a) => a.slug))}
              personal={data.personal}
              reload={again}
            />
          )}
          {!data.error && (
            <Box t="Composio">
              <Row
                lead={
                  <span class="ic">
                    <I n="key" />
                  </span>
                }
                t={`${data.personal ? "Personal key" : "Key"} ${data.key}`}
                d={data.env ? `From the variable ${data.env}` : "Kept encrypted on this machine"}
                right={
                  <>
                    <Btn i="edit" on={() => setK(true)}>
                      Change
                    </Btn>
                    {!data.env && (
                      <Btn k="d" i="trash" on={() => setDrop(true)}>
                        Remove
                      </Btn>
                    )}
                  </>
                }
              />
            </Box>
          )}
        </>
      )}
      <Confirm
        open={drop}
        close={() => setDrop(false)}
        t="Remove the Composio key?"
        act="Remove"
        keep="Keep it"
        on={forget}
      >
        Your bots stop using these apps until you add a key again. The apps stay connected in Composio.
      </Confirm>
      <Key open={key} close={() => setK(false)} done={again} />
      <Who app={app} bots={data?.bots ?? []} personal={data?.personal} close={() => setOpen("")} done={again} />
    </Page>
  );
}
