// What stands behind the home (lib/homebg). A change of light crosses over the one before it.
import { useEffect, useRef, useState } from "preact/hooks";
import { paint } from "../features/chat/homepaint";
import { drawGlow, lines } from "../kit/bg";
import { colorsOf, pick as faceOf } from "../kit/faces";
import { I, useFaces } from "../kit/kit";
import { still } from "../kit/move";
import { loadSettings, setSetting } from "../lib/actions";
import { artCredit, HOME_VIS_EVENT, homeArtOf } from "../lib/homeart";
import { useHomeBg, useTo } from "../lib/homebg";
import { current } from "../lib/theme";
import { arts, loadArt } from "./art";

/** Dots is a canvas that keeps moving while it is on screen. */
export function Dots({ make, cls = "" }: { make: (cv: HTMLCanvasElement) => { stop: () => void }; cls?: string }) {
  const r = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const l = make(r.current!);
    r.current!.style.opacity = "1";
    return l.stop;
  }, []);
  return <canvas ref={r} class={`dots ${cls}`} aria-hidden="true" />;
}

/** useMode is light or dark, followed. */
export function useMode() {
  const [m, set] = useState(current);
  useEffect(() => {
    const on = () => set(current());
    const o = new MutationObserver(on);
    o.observe(document.documentElement, { attributes: true, attributeFilter: ["data-mode"] });
    const q = matchMedia("(prefers-color-scheme: dark)");
    q.addEventListener("change", on);
    return () => (o.disconnect(), q.removeEventListener("change", on));
  }, []);
  return m;
}

const EMBER = ["#FFB56B", "#F2762E", "#C2410C", "#FFD9A8"];
const another = (n: number) => {
  const l = arts().filter((x) => x !== n);
  return l[Math.floor(Math.random() * l.length)] ?? 0;
};

export function Backdrop({ on, w }: { on: boolean; w: number }) {
  const kind = useHomeBg();
  const to = useTo();
  const mode = useMode();
  const faces = useFaces();
  const [art, setArt] = useState(-1);
  const [vis, setVis] = useState(0.6);
  const fixed = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  const seen = useRef("");
  const cols = to === "code" ? EMBER : colorsOf(faces[to] ?? faceOf(to));
  const key = [kind, kind === "painting" ? art + ":" + vis : "", kind === "glow" ? cols.join() : "", mode, w].join();
  useEffect(() => {
    document.documentElement.dataset.bg = kind;
    if (kind !== "painting" || art >= 0) return;
    void loadSettings()
      .catch(() => null)
      .then((s) => {
        const a = homeArtOf(s);
        fixed.current = a.mode === "fixed" && arts().includes(a.n);
        setVis(a.vis / 100);
        setArt(fixed.current ? a.n : another(-1));
      });
  }, [kind, art]);
  useEffect(() => {
    // Settings picked another painting: read the choice again.
    const f = () => setArt(-1);
    addEventListener("smithy:home-art", f);
    return () => removeEventListener("smithy:home-art", f);
  }, []);
  useEffect(() => {
    const f = (e: Event) => setVis((e as CustomEvent<number>).detail / 100);
    addEventListener(HOME_VIS_EVENT, f);
    return () => removeEventListener(HOME_VIS_EVENT, f);
  }, []);
  useEffect(() => {
    // The lines draw themselves: what was behind them goes, and is painted again when it is back.
    if (on && kind === "lines") {
      box.current!.querySelectorAll("canvas:not(.dots)").forEach((c) => c.remove());
      seen.current = "";
    }
    if (!on || seen.current === key || kind === "lines" || (kind === "painting" && art < 0)) return;
    const had = seen.current;
    seen.current = key;
    const h = box.current!;
    const cv = document.createElement("canvas");
    h.append(cv);
    let dead = false;
    const t = setTimeout(
      async () => {
        if (kind === "glow") drawGlow(cv, cols);
        else if (kind === "painting") {
          const img = await loadArt(art).catch(() => null);
          if (!img) return cv.remove();
          paint(cv, img, vis, art);
        } else cv.width = 1;
        if (dead) return;
        const olds = [...h.children].filter((c) => c !== cv);
        cv.style.opacity = "1";
        if (!still()) cv.animate({ opacity: [0, 1] }, { duration: olds.length ? 420 : 900, easing: "ease-out" });
        for (const o of olds)
          (o as HTMLElement)
            .animate({ opacity: [getComputedStyle(o).opacity, "0"] }, { duration: still() ? 1 : 420, fill: "forwards" })
            .finished.finally(() => o.remove());
      },
      had ? 20 : 0,
    );
    return () => {
      dead = true;
      clearTimeout(t);
      if (cv.style.opacity) return;
      cv.remove();
      seen.current = "";
    };
  }, [key, on]);
  const next = () => {
    const n = another(art);
    setArt(n);
    if (fixed.current) void setSetting("ui.home_art", String(n)).catch(() => {});
  };
  return (
    <>
      <div class={`back ${on ? "on" : ""} b-${kind}`} ref={box} aria-hidden="true">
        {kind === "lines" && on && <Dots key={mode + w} make={(cv) => lines(cv, still())} />}
      </div>
      {on && kind === "painting" && art >= 0 && (
        <p class="credit">
          <button type="button" class="ib s" aria-label="Another painting" onClick={next}>
            <I n="turn" z={15} />
          </button>
          {artCredit(art)}
        </p>
      )}
    </>
  );
}
