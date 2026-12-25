// What the pages Skills, Tools and Apps share: their tabs at the title and how each loads.
import { useEffect, useState } from "preact/hooks";
import { Glide } from "../kit/kit";
import { why } from "../lib/notify";
import { Failed } from "./failed";
import "./reach.css";

export const Tabs = ({ at }: { at: "skills" | "tools" | "apps" }) => (
  <Glide cls="seg reach-tabs" label="What agents can reach" nav>
    {(["skills", "tools", "apps"] as const).map((p) => (
      <a href={"#/" + p} aria-current={p === at ? "page" : undefined}>
        {p[0].toUpperCase() + p.slice(1)}
      </a>
    ))}
  </Glide>
);

/** useLoad reads once and again on demand. What it read stays on screen while it reads again. */
export function useLoad<T>(load: () => Promise<T>) {
  const [data, set] = useState<T>();
  const [err, setErr] = useState("");
  const again = () =>
    load().then(
      (x) => (set(() => x), setErr("")),
      (e) => setErr(why(e)),
    );
  useEffect(() => void again(), []);
  return { data, set, err, again };
}

/** Wait stands where a page's content will be: while it loads, and when it could not. */
export const Wait = ({ what, err, again }: { what: string; err: string; again: () => void }) =>
  err ? (
    <Failed what={what} err={err} again={again} />
  ) : (
    <div class="sk1 reach-wait" role="status" aria-label={`Loading ${what}`}>
      <i />
      <i />
      <i />
    </div>
  );
