// Gate is what the app shows when the daemon refuses or does not answer, and in the app build
// (desktop shell, detached PWA) when no server is set yet or the server speaks another API
// version, and everywhere when the daemon runs another smithy version than this build (lib/version):
// then it offers the one-click update. Loaded lazily: a working first load never needs it.
import "./gate.css";
import type { ComponentChildren } from "preact";
import { useState } from "preact/hooks";
import { getTarget } from "../lib/auth";
import { desktopShell } from "../lib/servers";
import { checkBase, daemonUI, saveTarget } from "../lib/target";
import type { Target } from "../lib/transport";
import { isLoopback, updateDaemon, updatePlan } from "../lib/update";
import type { VersionSkew } from "../lib/version";
import { Btn } from "../kit/kit";
import { Mark } from "./mark";

// GateAuth is the check that failed: denied, down (error), and in the app build unset or skew.
export type GateAuth = { state: string; error?: string; target?: Target; app?: string; daemon?: string };

// Card is the one screen of the gate: the mark, what happened, and what to do about it. The strip on
// top lets the desktop window be dragged where there is no bar.
const Card = ({ title, children, alert }: { title: string; children: ComponentChildren; alert?: boolean }) => (
  <main class="gate">
    <div class="gate-drag" data-tauri-drag-region />
    <div class="gate-card" role={alert ? "alert" : undefined}>
      <span class="gate-mark">
        <Mark />
      </span>
      <h1>{title}</h1>
      {children}
    </div>
  </main>
);

// Version is the blocking screen for a version skew, with the update that fits where the page runs.
function Version({ skew }: { skew: VersionSkew }) {
  const base = getTarget().base;
  const host = new URL(base || location.href).hostname;
  const invoke = desktopShell(window as never);
  const plan = updatePlan(skew, {
    appBuild: import.meta.env.MODE === "app",
    desktop: !!invoke,
    local: isLoopback(host),
    host,
  });
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState("");
  const go = async () => {
    setErr("");
    if (plan.action === "reload" || plan.action === "command") return location.reload();
    if (plan.action === "desktop") {
      setBusy("Installing the update…");
      return invoke?.("update_app").catch((e: unknown) => (setBusy(""), setErr(String(e))));
    }
    setBusy("Updating the daemon…");
    const why = await updateDaemon(base, skew.app, host);
    if (!why) return location.reload();
    setBusy("");
    setErr(why);
  };
  return (
    <Card title={plan.title} alert>
      <p>
        {plan.text}
        {plan.action === "command" && (
          <>
            {" "}
            <code>{plan.command}</code>
          </>
        )}
      </p>
      <Btn k="p" load={!!busy} off={!!busy} on={() => void go()}>
        {busy || plan.label}
      </Btn>
      {err && (
        <p class="gate-err" role="alert">
          {err}
        </p>
      )}
    </Card>
  );
}

// Connect sets the app build's server: its origin (https, or http too in the desktop app) and a
// paired device token.
function Connect({ why, second }: { why: string; second?: boolean }) {
  const [base, setBase] = useState("");
  const [token, setToken] = useState("");
  const [err, setErr] = useState(why === "no server set" ? "" : why);
  const go = (e: Event) => {
    e.preventDefault();
    const b = base.trim().replace(/\/+$/, "");
    const bad = checkBase(b, location.href, !!desktopShell(window as never));
    if (bad) return setErr(bad);
    saveTarget(localStorage, { base: b, token: token.trim() });
    location.reload();
  };
  return (
    <form class="gate-form" onSubmit={go}>
      <label>
        Server
        <input
          placeholder="https://machine.tailnet.ts.net"
          value={base}
          onInput={(e) => setBase(e.currentTarget.value)}
          spellcheck={false}
          autoCapitalize="none"
        />
      </label>
      <label>
        Device token
        <input
          type="password"
          placeholder="From smithy pair"
          value={token}
          onInput={(e) => setToken(e.currentTarget.value)}
          spellcheck={false}
        />
      </label>
      {err && (
        <p class="gate-err" role="alert">
          {err}
        </p>
      )}
      <button type="submit" class={second ? "btn" : "btn p"}>
        Connect
      </button>
    </form>
  );
}

// Here is the desktop app's first screen when this computer has no daemon running: start it and look
// again, or use a server.
function Here() {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const look = async () => {
    setBusy(true);
    setErr("");
    // Found, the shell opens the window again on it.
    const ok = await desktopShell(window as never)?.("find_daemon").catch(() => false);
    setBusy(false);
    if (!ok) setErr("Still not running on this computer");
  };
  return (
    <Card title="smithy is not running on this computer">
      <p>
        Start it in a terminal with <code>smithy daemon --bg</code>, then try again.
      </p>
      <Btn k="p" i="turn" load={busy} off={busy} on={() => void look()}>
        Try again
      </Btn>
      {err && (
        <p class="gate-err" role="alert">
          {err}
        </p>
      )}
      <p>Or use the smithy of another computer:</p>
      <Connect why="" second />
    </Card>
  );
}

export default function Gate({ auth }: { auth: GateAuth }) {
  const denied = auth.state === "denied";
  const skew = auth.state === "skew" && auth.target;
  if (auth.state === "version")
    return <Version skew={{ state: "version", app: auth.app ?? "", daemon: auth.daemon ?? "" }} />;
  if (auth.state === "unset" && auth.error === "no server set" && desktopShell(window as never)) return <Here />;
  if (auth.state === "unset")
    return (
      <Card title="Connect to a server">
        <p>
          A daemon served over https, with <code>daemon.origins</code> listing this page's origin.
        </p>
        <Connect why={auth.error ?? ""} />
      </Card>
    );
  if (skew)
    return (
      <Card title="This server speaks another version" alert>
        <p>
          This app and the daemon at <code>{skew.base}</code> do not share an API version. Its own page always matches
          it.
        </p>
        <Btn k="p" i="out" on={() => location.assign(daemonUI(skew))}>
          Open the server's own page
        </Btn>
      </Card>
    );
  return (
    <Card title={denied ? "Not signed in" : "The daemon did not answer"} alert>
      <p>
        {denied ? (
          <>
            On the computer where smithy runs, type <code>smithy web open</code>, or open the link that{" "}
            <code>smithy web</code> prints. This browser then stays signed in until you sign out in Settings.
          </>
        ) : (
          <>{auth.error?.replace(/^Error: /, "") || "Check that smithy daemon is running."}</>
        )}
      </p>
      <Btn i="turn" on={() => location.reload()}>
        Try again
      </Btn>
    </Card>
  );
}
