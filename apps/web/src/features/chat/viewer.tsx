// Viewer is an image at full size: the arrows go through the others of its message, Esc closes.
import { useEffect, useState } from "preact/hooks";
import { Btn, Dialog } from "../../kit/kit";
import { baseName } from "../../lib/images";
import { srcOf } from "./shot";

/** step is where a key takes you among n images, going round at the ends. */
export function step(at: number, n: number, key: string): number {
  if (key === "ArrowRight") return (at + 1) % n;
  if (key === "ArrowLeft") return (at - 1 + n) % n;
  return at;
}

type P = { sid: string; images: string[]; at: number; onClose: () => void };
export default function Viewer({ sid, images, at, onClose }: P) {
  const [i, setI] = useState(at);
  const [src, setSrc] = useState("");
  const p = images[i];
  const n = images.length;
  useEffect(() => {
    let old = false;
    setSrc("");
    srcOf(sid, p).then(
      (u) => old || setSrc(u),
      () => {},
    );
    return () => void (old = true);
  }, [sid, p]);
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const to = step(i, n, e.key);
      if (to !== i) (e.preventDefault(), setI(to));
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  });
  return (
    <Dialog open close={onClose} t={baseName(p)} w={920}>
      <figure class="vw">
        {src ? <img src={src} alt={baseName(p)} /> : <div class="vw-w">Loading</div>}
        {n > 1 && (
          <figcaption>
            <Btn s k="g" i="back" label="The one before" on={() => setI(step(i, n, "ArrowLeft"))} />
            {i + 1} of {n}
            <Btn s k="g" i="fwd" label="The next one" on={() => setI(step(i, n, "ArrowRight"))} />
          </figcaption>
        )}
      </figure>
    </Dialog>
  );
}
