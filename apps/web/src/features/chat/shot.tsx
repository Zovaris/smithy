// Shot is a picture of the chat, small; a click opens it big (viewer.tsx), with the others beside it.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import { I } from "../../kit/kit";
import { baseName, imageURL } from "../../lib/images";
import "./shot.css";

const Viewer = lazy(() => import("./viewer"));

// What you just added is shown from here, before the machine can serve it.
const mine = new Map<string, string>();
export const srcOf = (sid: string, path: string) =>
  mine.has(path) ? Promise.resolve(mine.get(path)!) : imageURL(sid, path);

type P = { sid: string; path: string; all?: string[]; z?: number; quiet?: boolean };
/** quiet leaves out a picture the machine will not serve: a path the agent only named. */
export default function Shot({ sid, path, all = [path], z = 88, quiet }: P) {
  const ref = useRef<HTMLButtonElement>(null);
  const [src, setSrc] = useState("");
  const [bad, setBad] = useState(false);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const o = new IntersectionObserver(
      (es) => {
        if (!es.some((e) => e.isIntersecting)) return;
        o.disconnect();
        srcOf(sid, path).then(setSrc, () => setBad(true));
      },
      { rootMargin: "200px" },
    );
    o.observe(el);
    return () => o.disconnect();
  }, [sid, path]);
  if (bad && quiet) return null;
  return (
    <>
      <button
        ref={ref}
        type="button"
        class={"shot" + (bad ? " bad" : "")}
        style={{ height: z, minWidth: z }}
        title={path}
        aria-label={bad ? baseName(path) + " is not available" : "Open the image " + baseName(path)}
        disabled={bad}
        onClick={() => setOpen(true)}
      >
        {src ? <img src={src} alt={baseName(path)} decoding="async" /> : <I n="image" z={18} />}
        {bad && z > 60 && <span>{baseName(path)} is not available</span>}
      </button>
      {open && (
        <Suspense fallback={null}>
          <Viewer sid={sid} images={all} at={Math.max(0, all.indexOf(path))} onClose={() => setOpen(false)} />
        </Suspense>
      )}
    </>
  );
}
Shot.seen = (path: string, f: Blob) => void mine.set(path, URL.createObjectURL(f));

export const Shots = ({ sid, images, quiet }: { sid: string; images: string[]; quiet?: boolean }) =>
  images.length ? (
    <div class="shots">
      {images.map((p) => (
        <Shot key={p} sid={sid} path={p} all={images} z={quiet ? 132 : 88} quiet={quiet} />
      ))}
    </div>
  ) : null;
