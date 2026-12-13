// Thumbs are a message's images inline: up to 320px, fetched only once scrolled into view; a
// click opens the lightbox (its own chunk) with the message's images. quiet drops an image the
// daemon will not serve (a path the agent only named); yours say they are missing.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import { baseName, imageURL } from "../../lib/images";
import "./images.css";

const Lightbox = lazy(() => import("./lightbox"));

function Thumb({ sid, path, quiet, onOpen }: { sid: string; path: string; quiet?: boolean; onOpen: () => void }) {
  const ref = useRef<HTMLButtonElement>(null);
  const [src, setSrc] = useState("");
  const [bad, setBad] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const load = () => imageURL(sid, path).then(setSrc, () => setBad(true));
    if (typeof IntersectionObserver === "undefined") return void load();
    const o = new IntersectionObserver(
      (es) => {
        if (es.some((e) => e.isIntersecting)) {
          o.disconnect();
          void load();
        }
      },
      { rootMargin: "200px" },
    );
    o.observe(el);
    return () => o.disconnect();
  }, [sid, path]);
  if (bad && quiet) return null;
  return (
    <button
      ref={ref}
      type="button"
      class={"thumb" + (bad ? " bad" : "")}
      title={path}
      aria-label={"Open image " + baseName(path)}
      onClick={onOpen}
      disabled={bad}
    >
      {src ? (
        <img src={src} alt={baseName(path)} loading="lazy" decoding="async" />
      ) : (
        <span class="t3">
          {bad ? "image not available: " : ""}
          {baseName(path)}
        </span>
      )}
    </button>
  );
}

export default function Thumbs({ sid, images, quiet }: { sid: string; images: string[]; quiet?: boolean }) {
  const [open, setOpen] = useState(-1);
  return (
    <div class="thumbs">
      {images.map((p, i) => (
        <Thumb key={p} sid={sid} path={p} quiet={quiet} onOpen={() => setOpen(i)} />
      ))}
      {open >= 0 && (
        <Suspense fallback={null}>
          <Lightbox sid={sid} images={images} at={open} onClose={() => setOpen(-1)} />
        </Suspense>
      )}
    </div>
  );
}
