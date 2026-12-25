import { render } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import "./theme/temper.css";
import "./kit/kit.css";
import "./glass.css";
import { getTarget, initAuth, onOtherTab, settle } from "./lib/auth";
import { DENIED_EVENT } from "./lib/transport";
import type { AppAuth } from "./lib/target";
import { checkVersion, VERSION_EVENT, type VersionSkew } from "./lib/version";
import { status } from "./lib/client";
import { initTheme } from "./lib/theme";
import { Mark } from "./components/mark";

// The first load is the ground, the bar and the check of who you are; the frame and what is in it
// come right behind, asked for at once so nothing waits twice.
const frame = import("./shell/frame");
const Frame = lazy(() => frame);
const GateView = lazy(() => import("./components/gate"));

type Auth =
  | { state: "checking" }
  | { state: "ok" }
  | { state: "denied" }
  | { state: "down"; error: string }
  | AppAuth
  | VersionSkew;

// useAuth is the first check: the daemon takes this page's token and runs this build's version
// (GET /v1/hello, read on connect and again whenever the daemon answers 426). A version skew wins.
// The token's answer is settled (lib/auth): taken, this browser remembers it; refused, it is forgotten
// and the page says so. A 401 later checks once more, so a session that ended shows it too.
function useAuth(): Auth {
  const [a, put] = useState<Auth>({ state: "checking" });
  const now = useRef(a.state);
  const set = (n: Auth) =>
    put((p) => {
      const to = p.state === "version" ? p : n;
      now.current = to.state;
      return to;
    });
  useEffect(() => {
    const skew = () => void checkVersion(getTarget().base).then((s) => s && set(s));
    skew();
    addEventListener(VERSION_EVENT, skew);
    const off = () => removeEventListener(VERSION_EVENT, skew);
    if (import.meta.env.MODE === "app") {
      import("./lib/target").then((m) => m.appAuth()).then(set, (e) => set({ state: "down", error: String(e) }));
      return off;
    }
    const check = (): Promise<void> =>
      status("/v1/state")
        .then((c) => {
          if (c === 401 && settle(false)) return check();
          if (c === 200) settle(true);
          set(c === 200 ? { state: "ok" } : c === 401 ? { state: "denied" } : { state: "down", error: `HTTP ${c}` });
        })
        .catch((e) => set({ state: "down", error: String(e) }));
    void check();
    // Only a page that was in asks again, one at a time; a refusal then starts it clean, at the gate.
    let asking = false;
    const denied = () => {
      if (now.current !== "ok" || asking) return;
      asking = true;
      status("/v1/state").then(
        (c) => (c === 401 ? (settle(false), location.reload()) : (asking = false)),
        () => (asking = false),
      );
    };
    addEventListener(DENIED_EVENT, denied);
    const tabs = onOtherTab(
      () => location.reload(),
      () => now.current === "denied" && location.reload(),
    );
    return () => (off(), tabs(), removeEventListener(DENIED_EVENT, denied));
  }, []);
  return a;
}

function App() {
  const auth = useAuth();
  const empty = (
    <div class="app">
      <header class="bar" data-tauri-drag-region>
        <div class="l">
          <div class="cps">
            <span class="cb brand">
              <span class="logo">
                <Mark />
              </span>
            </span>
          </div>
        </div>
      </header>
    </div>
  );
  if (auth.state === "checking") return empty;
  return <Suspense fallback={empty}>{auth.state === "ok" ? <Frame /> : <GateView auth={auth} />}</Suspense>;
}

initTheme();
// Geist arrives after the app is on screen (theme/fonts.css): the first paint never waits on it.
const show = () => (render(<App />, document.getElementById("app")!), void import("./theme/fonts.css"));
// The app build finds its daemon first (lib/target, off the daemon build's first load).
if (import.meta.env.MODE === "app") import("./lib/target").then((m) => (m.initApp(), show()));
else {
  initAuth();
  show();
}

if (import.meta.env.PROD && "serviceWorker" in navigator)
  navigator.serviceWorker.register(import.meta.env.BASE_URL + "sw.js").catch(() => {});
