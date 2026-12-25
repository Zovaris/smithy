// Settings: first run, the agents, and every config key, one section at a time (#/setup/<id>,
// #/settings/<id> too). On a wide window the sections are the card at the left.
import { createPortal, lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import { Glide, I, type Icon, Page, Row, Search, Select, Switch } from "../kit/kit";
import { loadSettings, setServe, type Settings } from "../lib/actions";
import { getJSON, postJSON } from "../lib/client";
import { loadSetup as refresh } from "../lib/live";
import { versionLine } from "../lib/parity";
import { type Found, openSection, partsOf, search, SECTIONS } from "../lib/settingsnav";
import { loadSetup, type Setup as S } from "../lib/setup";
import { Failed } from "./failed";
import Agents from "./settings/agents";
import { ConfigBoxes, type Ctx } from "./settings/config";
import Devices from "./settings/devices";
import Keys from "./settings/keys";
import SessionKit from "./settings/kit";
import { say, SRow, why } from "./settings/parts";
import "./settings/settings.css";

const Appearance = lazy(() => import("./settings/appearance"));
const Channels = lazy(() => import("./settings/channels"));
const Doctor = lazy(() => import("./settings/doctor"));
const Models = lazy(() => import("./settings/models"));
const Notifications = lazy(() => import("./settings/notifications"));
const Servers = lazy(() => import("./settings/servers"));
const Storage = lazy(() => import("./settings/storage"));
const You = lazy(() => import("./settings/you"));

// These sections are the settings themselves: without them there is nothing to draw.
const NEEDS = [
  "you",
  "appearance",
  "models",
  "sessions",
  "safety",
  "keys",
  "workflow",
  "tend",
  "serve",
  "notifications",
  "advanced",
];

type Hosts = { host: string; added: boolean }[];

function Suggested() {
  const [hosts, setHosts] = useState<Hosts>([]);
  const [busy, setBusy] = useState(false);
  const load = () =>
    getJSON<{ suggested?: Hosts }>("/v1/guard").then(
      (g) => setHosts(g?.suggested ?? []),
      () => {},
    );
  useEffect(() => void load(), []);
  const missing = hosts.filter((h) => !h.added);
  if (!missing.length) return null;
  const add = async () => {
    setBusy(true);
    await postJSON("/v1/guard/suggested").catch((e) => say("error: " + why(e)));
    setBusy(false);
    await load();
    dispatchEvent(new CustomEvent("smithy:settings-changed"));
  };
  return (
    <SRow
      id="set-hosts"
      t="Suggested sites"
      d={
        <>
          Not allowed yet:{" "}
          {missing
            .slice(0, 3)
            .map((h) => h.host)
            .join(", ")}
          {missing.length > 3 ? ` and ${missing.length - 3} more` : ""}
        </>
      }
    >
      <button type="button" class="btn" disabled={busy} onClick={() => void add()}>
        Allow {missing.length}
      </button>
    </SRow>
  );
}

function Launch({ st, saved }: { st: Settings; saved: () => unknown }) {
  const [on, setOn] = useState(st.serve);
  useEffect(() => setOn(st.serve), [st]);
  const set = (v: boolean) => {
    setOn(v);
    setServe(v).then(saved, (x) => (setOn(!v), say("error: " + why(x))));
  };
  // It only says something while auto mode is on, or while a pause is still in place.
  if (on && st.settings.find((r) => r.key === "auto.enabled")?.value !== "true") return null;
  return (
    <SRow
      id="set-launch"
      t="Pause"
      d={
        on
          ? "Keep looking for issues but start nothing new."
          : "Nothing new starts, and Tend only watches, until you turn this off."
      }
    >
      <Switch label="Pause" on={!on} set={(x) => set(!x)} />
    </SRow>
  );
}

// jump scrolls to a row once its section has drawn it, and marks it for a moment.
function jump(id: string) {
  const end = Date.now() + 4000;
  const look = () => {
    const e = document.getElementById(id);
    if (!e) return void (Date.now() < end && setTimeout(look, 80));
    e.scrollIntoView({ block: "center" });
    e.classList.add("set-hit");
    (e.querySelector("input, button, [tabindex]") as HTMLElement | null)?.focus({ preventScroll: true });
    setTimeout(() => e.classList.remove("set-hit"), 2400);
  };
  setTimeout(look, 60);
}

function Sections({ sec, pick, version }: { sec: string; pick: (id: string) => void; version: string }) {
  const [app, setApp] = useState<Element | null>(null);
  useLayoutEffect(() => setApp(document.querySelector(".app")), []);
  if (!app) return null;
  return createPortal(
    <aside class="float left secs set-secs">
      <Glide nav label="Settings sections">
        {SECTIONS.map((x, i) => (
          <>
            {x.group !== SECTIONS[i - 1]?.group && <h3>{x.group}</h3>}
            <button type="button" aria-current={x.id === sec ? "page" : undefined} onClick={() => pick(x.id)}>
              <I n={x.icon as Icon} z={16} />
              {x.label}
            </button>
          </>
        ))}
      </Glide>
      <p class="set-ver">{versionLine(version)}</p>
    </aside>,
    app,
  );
}

export default function Setup() {
  const [s, setS] = useState<S | null>(null);
  const [st, setSt] = useState<Settings | null>(null);
  const [stErr, setStErr] = useState("");
  const [err, setErr] = useState("");
  const [q, setQ] = useState("");
  const [version, setVersion] = useState("");
  const [opened, setOpened] = useState("");
  const [loc] = useHashLocation();
  const sec = openSection(loc);
  const meta = SECTIONS.find((x) => x.id === sec)!;
  const loadSt = () =>
    loadSettings().then(
      (x) => (setSt(x), setStErr("")),
      (x) => setStErr(why(x)),
    );
  const load = () => {
    loadSetup().then(
      (x) => (setS(x), setErr("")),
      (x) => setErr(why(x)),
    );
    loadSt();
    refresh();
  };
  useEffect(() => {
    load();
    getJSON<{ version?: string }>("/v1/state").then(
      (x) => setVersion(x?.version ?? ""),
      () => {},
    );
    addEventListener("smithy:settings-changed", loadSt);
    return () => removeEventListener("smithy:settings-changed", loadSt);
  }, []);
  // Esc goes back to where Settings was opened from, unless a field, menu or dialog has it.
  useEffect(() => {
    const k = (x: KeyboardEvent) => {
      const t = x.target as HTMLElement;
      if (x.key !== "Escape" || x.defaultPrevented || t.closest?.("input, textarea, select, dialog, .pop")) return;
      if (document.querySelector("dialog[open], .pop, .pal")) return;
      if (history.length > 1) history.back();
      else navigate("/new");
    };
    addEventListener("keydown", k);
    return () => removeEventListener("keydown", k);
  }, []);
  const pick = (id: string) => {
    setQ("");
    setOpened("");
    navigate("/setup/" + id, { replace: true });
    const sc = document.querySelector<HTMLElement>(".view .scroll");
    if (sc) sc.scrollTop = 0;
  };
  const go = (f: Found) => {
    pick(f.sec);
    if (f.more) setOpened(f.id);
    jump(f.id);
  };
  const ctx: Ctx = { agents: s?.agents ?? [], rows: st?.settings ?? [], saved: loadSt };
  const found = search(q, st?.settings ?? []);

  const config = () => {
    const extra =
      sec === "serve"
        ? { "Auto mode": <Launch st={st!} saved={loadSt} /> }
        : sec === "safety"
          ? { "On the web": <Suggested /> }
          : undefined;
    return (
      <>
        <ConfigBoxes key={sec + opened} parts={partsOf(sec, st!.settings)} ctx={ctx} open={!!opened} extra={extra} />
        {sec === "sessions" && st!.prompt && (
          <section class="box" id="set-prompt">
            <h2>
              System prompt
              <span class="sp" />
              <span class="set-note">What smithy tells every agent about itself</span>
            </h2>
            <div>
              <SRow
                t={st!.prompt.active ? "Yours is in use" : "Smithy's own is in use"}
                d={
                  <span class="set-wrap">
                    {st!.prompt.active ? "Delete this file to go back to smithy's: " : "To replace it, write yours in "}
                    <code>{st!.prompt.path}</code>
                  </span>
                }
              />
            </div>
          </section>
        )}
      </>
    );
  };

  const body = () => {
    if (NEEDS.includes(sec) && !st)
      return stErr ? (
        <Failed what="the settings" err={stErr} again={load} />
      ) : (
        <Loading page={false} label="Reading the settings" />
      );
    if ((sec === "agents" || sec === "kit") && !s)
      return err ? (
        <Failed what="the agents" err={err} again={load} />
      ) : (
        <Loading page={false} label="Reading the agents" />
      );
    if (sec === "agents") return <Agents s={s!} reload={load} />;
    if (sec === "kit") return <SessionKit s={s!} reload={load} />;
    if (sec === "keys") return <Keys st={st!} saved={loadSt} />;
    if (sec === "you") return <You st={st!} saved={load} />;
    if (sec === "devices") return <Devices st={st} ctx={ctx} open={!!opened} />;
    if (sec === "appearance") return <Appearance st={st!} ctx={ctx} />;
    if (sec === "servers") return <Servers />;
    if (sec === "models") return <Models st={st!} ctx={ctx} open={!!opened} />;
    if (sec === "notifications") return <Notifications st={st!} ctx={ctx} open={!!opened} />;
    if (sec === "storage") return <Storage />;
    if (sec === "doctor") return <Doctor />;
    if (sec === "channels")
      return (
        <>
          <Channels st={st} />
          {st && <ConfigBoxes parts={partsOf(sec, st.settings)} ctx={ctx} open={!!opened} />}
        </>
      );
    return config();
  };

  return (
    <div class="sets set-page">
      <Page t={q.trim() ? "Settings" : meta.label} tools={<Search v={q} set={setQ} label="Find a setting" />}>
        {!q.trim() && <p class="set-about">{meta.about}</p>}
        <div class="set-jump">
          <Select
            v={meta.label}
            label="Settings section"
            of={SECTIONS.map((x) => x.label)}
            set={(l) => pick(SECTIONS.find((x) => x.label === l)!.id)}
          />
        </div>
        {q.trim() ? (
          <section class="box">
            <div>
              {found.map((f) => (
                <Row
                  key={f.sec + f.id}
                  t={f.t}
                  d={f.d}
                  on={() => go(f)}
                  right={<span class="t3">{SECTIONS.find((x) => x.id === f.sec)?.label}</span>}
                />
              ))}
              {!found.length && <p class="set-none">No setting matches "{q.trim()}".</p>}
            </div>
          </section>
        ) : (
          <div key={sec}>
            <Suspense fallback={<p class="set-none">Loading</p>}>{body()}</Suspense>
          </div>
        )}
        <p class="set-ver set-ver-page">{versionLine(version)}</p>
      </Page>
      <Sections sec={sec} pick={pick} version={version} />
    </div>
  );
}
