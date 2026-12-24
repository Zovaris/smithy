import { render } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import "./theme/temper.css";
import "./kit/kit.css";
import "./glass.css";
import { getTarget, initAuth } from "./lib/auth";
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
function useAuth(): Auth {
  const [a, put] = useState<Auth>({ state: "checking" });
  const set = (n: Auth) => put((p) => (p.state === "version" ? p : n));
  useEffect(() => {
    const skew = () => void checkVersion(getTarget().base).then((s) => s && put(s));
    skew();
    addEventListener(VERSION_EVENT, skew);
    const off = () => removeEventListener(VERSION_EVENT, skew);
    if (import.meta.env.MODE === "app") {
      import("./lib/target").then((m) => m.appAuth()).then(set, (e) => set({ state: "down", error: String(e) }));
      return off;
    }
    status("/v1/state")
      .then((c) =>
        set(c === 200 ? { state: "ok" } : c === 401 ? { state: "denied" } : { state: "down", error: `HTTP ${c}` }),
      )
      .catch((e) => set({ state: "down", error: String(e) }));
    return off;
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
