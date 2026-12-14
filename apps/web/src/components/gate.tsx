// Gate is what the app shows when the daemon refuses or does not answer, and in the app build
// (desktop shell, detached PWA) when no server is set yet or the server speaks another API
// version, and everywhere when the daemon runs another smithy version than this build (lib/version):
// then it offers the one-click update. Loaded lazily: a working first load never needs it.
import { Button } from "@zovaris/sephiro/button";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import { Input } from "@zovaris/sephiro/input";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/empty-state.css";
import "@zovaris/sephiro/css/input.css";
import "./gate.css";
import { useState } from "preact/hooks";
import { getTarget } from "../lib/auth";
import { desktopShell } from "../lib/servers";
import { checkBase, daemonUI, saveTarget } from "../lib/target";
import type { Target } from "../lib/transport";
import { isLoopback, updateDaemon, updatePlan } from "../lib/update";
import type { VersionSkew } from "../lib/version";
import Splash from "./splash";

// GateAuth is the check that failed: denied, down (error), and in the app build unset or skew.
export type GateAuth = { state: string; error?: string; target?: Target; app?: string; daemon?: string };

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
    <div class="gate">
      <Splash />
      <EmptyState
        role="alert"
        icon={null}
        title={plan.title}
        description={
          <>
            {plan.text}
            {plan.action === "command" && (
              <>
                {" "}
                <code>{plan.command}</code>
              </>
            )}
          </>
        }
        action={
          <div class="gate-form">
            <Button onClick={() => void go()} disabled={!!busy}>
              {busy || plan.label}
            </Button>
            {err && (
              <p class="gate-err" role="alert">
                {err}
              </p>
            )}
          </div>
        }
      />
    </div>
  );
}

// Connect sets the app build's server: its https origin and a paired device token.
function Connect({ why }: { why: string }) {
  const [base, setBase] = useState("");
  const [token, setToken] = useState("");
  const [err, setErr] = useState(why === "no server set" ? "" : why);
  const go = (e: Event) => {
    e.preventDefault();
    const b = base.trim().replace(/\/+$/, "");
    const bad = checkBase(b, location.href);
    if (bad) return setErr(bad);
    saveTarget(localStorage, { base: b, token: token.trim() });
    location.reload();
  };
  return (
    <form class="gate-form" onSubmit={go}>
      <Input
        aria-label="Server"
        placeholder="https://machine.tailnet.ts.net"
        value={base}
        onInput={(e) => setBase(e.currentTarget.value)}
        spellcheck={false}
      />
      <Input
        aria-label="Token"
        type="password"
        placeholder="device token (smithy pair)"
        value={token}
        onInput={(e) => setToken(e.currentTarget.value)}
        spellcheck={false}
      />
      {err && (
        <p class="gate-err" role="alert">
          {err}
        </p>
      )}
      <Button type="submit">Connect</Button>
    </form>
  );
}

export default function Gate({ auth }: { auth: GateAuth }) {
  const denied = auth.state === "denied";
  const skew = auth.state === "skew" && auth.target;
  if (auth.state === "version")
    return <Version skew={{ state: "version", app: auth.app ?? "", daemon: auth.daemon ?? "" }} />;
  if (auth.state === "unset")
    return (
      <div class="gate">
        <Splash />
        <EmptyState
          icon={null}
          title="Connect to a server"
          description={
            <>
              A daemon served over https, with <code>daemon.origins</code> listing this page's origin.
            </>
          }
          action={<Connect why={auth.error ?? ""} />}
        />
      </div>
    );
  if (skew)
    return (
      <div class="gate">
        <Splash />
        <EmptyState
          role="alert"
          icon={null}
          title="This server speaks another version"
          description={
            <>
              This app and the daemon at <code>{skew.base}</code> do not share an API version. Its own page always
              matches it.
            </>
          }
          action={<Button onClick={() => location.assign(daemonUI(skew))}>Open the server's own UI</Button>}
        />
      </div>
    );
  return (
    <div class="gate">
      <Splash />
      <EmptyState
        role="alert"
        icon={null}
        title={denied ? "Not signed in" : "The daemon did not answer"}
        description={
          denied ? (
            <>
              Run <code>smithy web</code> and open the link it prints.
            </>
          ) : (
            <>
              {auth.error}. Is <code>smithy daemon</code> running?
            </>
          )
        }
      />
    </div>
  );
}
