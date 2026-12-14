// Lightbox is one image full size in a modal dialog: Esc closes, left and right step through the
// message's images, a click on the backdrop closes.
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";
import { useEffect, useRef, useState } from "preact/hooks";
import { baseName, imageURL } from "../../lib/images";

export function step(at: number, n: number, key: string): number {
  if (key === "ArrowRight") return (at + 1) % n;
  if (key === "ArrowLeft") return (at - 1 + n) % n;
  return at;
}

export default function Lightbox({
  sid,
  images,
  at,
  onClose,
}: {
  sid: string;
  images: string[];
  at: number;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const [i, setI] = useState(at);
  const [src, setSrc] = useState("");
  useEffect(() => {
    const d = ref.current;
    if (d && !d.open) d.showModal?.();
  }, []);
  useEffect(() => {
    setSrc("");
    imageURL(sid, images[i]).then(setSrc, () => setSrc(""));
  }, [sid, images, i]);
  const p = images[i];
  return (
    <dialog
      ref={ref}
      class="lightbox"
      aria-label={"Image " + baseName(p)}
      onClose={onClose}
      onCancel={onClose}
      onClick={(e) => {
        if (e.target === ref.current) ref.current?.close();
      }}
      onKeyDown={(e) => {
        const n = step(i, images.length, e.key);
        if (n !== i) {
          e.preventDefault();
          setI(n);
        }
      }}
    >
      <figure>
        {src ? <img src={src} alt={baseName(p)} /> : <div class="lb-wait t3">Loading {baseName(p)}</div>}
        <figcaption>
          <span class="mono lb-name" title={p}>
            {baseName(p)}
          </span>
          {images.length > 1 && (
            <span class="t3">
              {i + 1} of {images.length}
            </span>
          )}
          {images.length > 1 && (
            <Button
              variant="quiet"
              size="sm"
              aria-label="Previous image"
              onClick={() => setI(step(i, images.length, "ArrowLeft"))}
            >
              ←
            </Button>
          )}
          {images.length > 1 && (
            <Button
              variant="quiet"
              size="sm"
              aria-label="Next image"
              onClick={() => setI(step(i, images.length, "ArrowRight"))}
            >
              →
            </Button>
          )}
          <Button variant="quiet" size="sm" aria-label="Close" onClick={() => ref.current?.close()}>
            Close
          </Button>
        </figcaption>
      </figure>
    </dialog>
  );
}
