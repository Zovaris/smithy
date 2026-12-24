// Appearance: light or dark, the colours, what stands behind the home, movement and the small things.
import { useEffect, useRef, useState } from "preact/hooks";
import { paint } from "../../features/chat/homepaint";
import { drawGlow, lines } from "../../kit/bg";
import { Box, I, Switch } from "../../kit/kit";
import { still } from "../../kit/move";
import { loadSettings, setSetting, type Settings, unsetSetting } from "../../lib/actions";
import { api } from "../../lib/auth";
import { applyLevel, desktopGlass, type GlassState, levelOf, showGlass } from "../../lib/glass";
import { ART, homeArtOf, HOME_VIS_EVENT, homeArtValue, keepVis } from "../../lib/homeart";
import { HOME_BG, type HomeBg, useFire, useHomeBg } from "../../lib/homebg";
import { swatches } from "../../lib/palettes";
import { setPref, usePref } from "../../lib/prefs";
import { placeOf } from "../../lib/settingsnav";
import {
  applyAccent,
  chosen,
  current,
  saveAccent,
  setMode,
  stillOf,
  THEMES,
  type ThemeName,
  themeOf,
} from "../../lib/theme";
import { arts, loadArt } from "../../shell/art";
import { useMode } from "../../shell/backdrop";
import { ConfigRow, type Ctx } from "./config";
import { failed, Pick, say, SRow, why } from "./parts";

const EMBER = ["#FFB56B", "#F2762E", "#C2410C", "#FFD9A8"];
const MODES = ["system", "light", "dark"] as const;

export default function Appearance({ st, ctx }: { st: Settings; ctx: Ctx }) {
  const mode = useMode();
  const [pick, setPick] = useState(chosen);
  const [theme, setTheme] = useState<ThemeName>(() => themeOf(st));
  useEffect(() => setTheme(themeOf(st)), [st]);
  const [sw, setSw] = useState<Awaited<ReturnType<typeof swatches>>>({});
  useEffect(() => void swatches(current() === "dark").then(setSw), [mode]);
  // A rejected theme (an older daemon) says so once and puts the last one back.
  const paintWith = (n: ThemeName) => {
    const was = theme;
    setTheme(n);
    saveAccent(api, n).then(ctx.saved, (e) => (setTheme(was), applyAccent(was), say("error: " + why(e))));
  };
  const rows = st.settings.filter((r) => placeOf(r)?.sec === "appearance");
  const reduce = st.settings.find((r) => r.key === "ui.reduce_motion");
  return (
    <>
      <section class="box" id="set-mode">
        <h2>Mode</h2>
        <div class="pad">
          <div class="pics three" role="group" aria-label="Mode">
            {MODES.map((m) => (
              <button type="button" aria-pressed={pick === m} onClick={() => (setMode(m), setPick(m))}>
                <span class={`mini m-${m}`} aria-hidden="true">
                  <i />
                  <i />
                  <i />
                </span>
                {m}
              </button>
            ))}
          </div>
        </div>
      </section>
      <section class="box" id="set-theme">
        <h2>
          Colours
          <span class="sp" />
          <span class="set-note">Shared with the terminal</span>
        </h2>
        <div class="pad">
          <div class="pics nine" role="group" aria-label="Colour theme">
            {THEMES.map((t) => {
              const w = sw[t.name];
              return (
                <button type="button" aria-pressed={t.name === theme} title={t.hint} onClick={() => paintWith(t.name)}>
                  <span class="sw3" aria-hidden="true" style={w && { background: w.bg }}>
                    {w && (
                      <>
                        <i style={{ background: w.text }} />
                        <i style={{ background: w.accent }} />
                      </>
                    )}
                  </span>
                  {t.name}
                </button>
              );
            })}
          </div>
        </div>
      </section>
      <Behind st={st} ctx={ctx} mode={mode} theme={theme} />
      <Box t="Movement">
        <Forge />
        <Faces />
        {reduce && <Still on={reduce.value === "true"} saved={ctx.saved} />}
      </Box>
      <Glass st={st} />
      {rows.length > 0 && (
        <Box t="Details">
          {rows.map((r) => (
            <ConfigRow key={r.key} r={r} ctx={ctx} />
          ))}
        </Box>
      )}
    </>
  );
}

function Forge() {
  const fire = useFire();
  return (
    <SRow id="set-forge" t="The forge" d="Fire at both sides of a chat while someone works. Kept on this device.">
      <Switch label="The forge" on={fire} set={(on) => setPref("forge", on ? "on" : "off")} />
    </SRow>
  );
}

function Faces() {
  const move = usePref("faces", "on") !== "off";
  return (
    <SRow id="set-faces" t="Faces move" d="When they greet you, work or finish. Kept on this device.">
      <Switch label="Faces move" on={move} set={(on) => setPref("faces", on ? "on" : "off")} />
    </SRow>
  );
}

function Still({ on, saved }: { on: boolean; saved: () => unknown }) {
  const [v, setV] = useState(on);
  useEffect(() => setV(on), [on]);
  const set = (x: boolean) => {
    setV(x);
    stillOf({ settings: [{ key: "ui.reduce_motion", value: String(x) }] });
    setSetting("ui.reduce_motion", String(x)).then(saved, (e) => (setV(!x), say("error: " + why(e))));
  };
  return (
    <SRow id="set-still" t="Reduce motion" d="Also stills the terminal. Your system's setting is always followed.">
      <Switch label="Reduce motion" on={v} set={set} />
    </SRow>
  );
}

// Preview is one background drawn small, the way the home draws it.
function Preview({ kind, art, vis }: { kind: HomeBg; art: number; vis: number }) {
  const r = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const cv = r.current!;
    let dead = false;
    let loop: { stop: () => void } | undefined;
    const t = setTimeout(() => {
      if (kind === "glow") drawGlow(cv, EMBER);
      else if (kind === "lines") loop = lines(cv, still());
      else if (kind === "painting")
        void loadArt(art).then(
          (img) => !dead && paint(cv, img, vis / 100, art),
          () => {},
        );
    }, 30);
    return () => {
      dead = true;
      clearTimeout(t);
      loop?.stop();
    };
  }, [kind, art, vis]);
  return (
    <span class="mini set-preview" aria-hidden="true">
      <canvas ref={r} />
    </span>
  );
}

function Behind({ st, ctx, mode, theme }: { st: Settings; ctx: Ctx; mode: string; theme: string }) {
  const bg = useHomeBg();
  const [a, setA] = useState(() => homeArtOf(st));
  useEffect(() => setA(homeArtOf(st)), [st]);
  const have = arts();
  const shown = a.mode === "fixed" && have.includes(a.n) ? a.n : have[0];
  // One pending save of the strength, sent at once if the page closes first.
  const t = useRef<{ id: number; v: number } | null>(null);
  const flush = () => {
    const p = t.current;
    if (!p) return;
    clearTimeout(p.id);
    t.current = null;
    setSetting("ui.home_art_vis", String(p.v)).then(ctx.saved, (e) =>
      say("Warning: the strength is kept on this device only (" + why(e) + ")"),
    );
  };
  useEffect(() => flush, []);
  const vis = (v: number) => {
    setA((was) => ({ ...was, vis: v }));
    keepVis(v);
    dispatchEvent(new CustomEvent(HOME_VIS_EVENT, { detail: v }));
    if (t.current) clearTimeout(t.current.id);
    t.current = { id: window.setTimeout(flush, 300), v };
  };
  const painting = (x: string) => {
    const next = { ...a, mode: x === "random" ? ("random" as const) : ("fixed" as const), n: Number(x) || 0 };
    setA(next);
    (x === "random" ? unsetSetting("ui.home_art") : setSetting("ui.home_art", homeArtValue(next))).then(
      () => (dispatchEvent(new CustomEvent("smithy:home-art")), ctx.saved()),
      (e) => say("error: " + why(e)),
    );
  };
  return (
    <section class="box" id="set-home">
      <h2>Behind the home</h2>
      <div class="pad">
        <div class="pics four" role="group" aria-label="Behind the home">
          {HOME_BG.map((x) => (
            <button type="button" aria-pressed={bg === x.v} title={x.hint} onClick={() => setPref("home_bg", x.v)}>
              <Preview key={x.v + mode + theme} kind={x.v} art={shown} vis={Math.max(a.vis, 60)} />
              {x.label}
            </button>
          ))}
        </div>
      </div>
      {bg === "painting" && (
        <div>
          <SRow
            t="Painting"
            d={have.length > 3 ? "A public-domain painting, printed in dots." : "The desktop app has twenty."}
          >
            <Pick
              menu
              label="Painting"
              v={a.mode === "fixed" && have.includes(a.n) ? String(a.n) : "random"}
              of={[["random", "A new one each time"], ...have.map((n): [string, string] => [String(n), ART[n][1]])]}
              set={painting}
            />
          </SRow>
          <SRow t="Strength" d="How dense the dots are.">
            <Range label="Painting strength" min={0} max={100} v={a.vis} set={vis} />
          </SRow>
        </div>
      )}
    </section>
  );
}

const Range = ({
  label,
  v,
  set,
  min,
  max,
}: {
  label: string;
  v: number;
  set: (v: number) => void;
  min: number;
  max: number;
}) => (
  <span class="set-range">
    <input
      type="range"
      aria-label={label}
      min={min}
      max={max}
      step={5}
      value={v}
      onInput={(e) => set(Number(e.currentTarget.value))}
    />
    <output>{v}</output>
  </span>
);

// The desktop app's translucent window (lib/glass); a browser never shows it.
function Glass({ st }: { st: Settings }) {
  const d = desktopGlass(window as Parameters<typeof desktopGlass>[0]);
  const [g, setG] = useState<GlassState | null>(null);
  useEffect(() => void d?.get().then(setG, () => setG(null)), []);
  const [level, setLevel] = useState(() => levelOf(st));
  useEffect(() => setLevel(levelOf(st)), [st]);
  const t = useRef<{ id: number; v: number } | null>(null);
  const flush = () => {
    const p = t.current;
    if (!p) return;
    clearTimeout(p.id);
    t.current = null;
    setSetting("ui.transparency_level", String(p.v)).then(
      () => loadSettings(),
      (e) => say("Warning: transparency is kept on this device only (" + why(e) + ")"),
    );
  };
  useEffect(() => flush, []);
  if (!d || !g?.supported) return null;
  const flip = (on: boolean) =>
    d
      .set(on)
      .then(
        () => (
          setSetting("ui.transparency", on ? "on" : "off").catch(() => {}),
          d.get().then((n) => (setG(n), showGlass(n.active)))
        ),
        failed("Could not change transparency"),
      );
  const move = (n: number) => {
    setLevel(n);
    applyLevel(n);
    if (t.current) clearTimeout(t.current.id);
    t.current = { id: window.setTimeout(flush, 300), v: n };
  };
  const on = g.on && !g.reduce;
  return (
    <Box t="Window">
      <SRow
        id="set-glass"
        t="Translucent window"
        d={
          g.reduce
            ? "Off while the system's Reduce transparency is on."
            : "The window's ground lets the desktop show through. Cards and panels stay solid."
        }
      >
        {g.reduce ? <span class="badge">off</span> : <Switch label="Translucent window" on={on} set={flip} />}
      </SRow>
      {on && (
        <SRow t="Transparency" d="How solid the tint over the desktop is. Lower lets more of it through.">
          <Range label="Transparency" min={40} max={95} v={level} set={move} />
        </SRow>
      )}
    </Box>
  );
}
