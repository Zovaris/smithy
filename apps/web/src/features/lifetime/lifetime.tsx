// What you have done with smithy, from the events log: its totals (Stats) and a square per day (Usage).
import { useEffect, useState } from "preact/hooks";
import { Box } from "../../kit/kit";
import { Read } from "../../components/read";
import { date, type Day, kilo, type Life, loadLife, tiles, total } from "./model";
import "./lifetime.css";

const day = (iso: string) =>
  new Date(iso + "T12:00:00").toLocaleDateString("en", { weekday: "long", day: "numeric", month: "long" });
const said = (d: Day) =>
  total(d)
    ? `${day(d.day)}: ${kilo(total(d))} tokens, ${d.sessions ?? 0} sessions, ${d.runs ?? 0} messages, $${(d.cost ?? 0).toFixed(2)}`
    : `${day(d.day)}: nothing`;

// Heat is a square per day, a column per week; the daemon sets each day's level (a quarter of your
// active days, by tokens). A phone has room for fewer weeks.
export function Heat({ life }: { life: Life }) {
  const [wide, setWide] = useState(() => innerWidth >= 720);
  useEffect(() => {
    const size = () => setWide(innerWidth >= 720);
    addEventListener("resize", size);
    return () => removeEventListener("resize", size);
  }, []);
  const weeks = wide ? 26 : 18;
  const [at, setAt] = useState(-1);
  // The series starts on a Sunday, so whole columns are cut off the front.
  const days = life.series.slice(Math.max(0, Math.ceil(life.series.length / 7) - weeks) * 7);
  const today = new Date();
  const key = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
  const past = days.filter((d) => d.day <= key);
  const hint = at < 0 ? "Each square is a day. Choose one to read it." : said(past[at]);
  return (
    <Box
      t={`The last ${weeks} weeks`}
      r={
        <span class="t3">
          {life.days_used} active {life.days_used === 1 ? "day" : "days"}
          {life.first ? " since " + date(life.first) : ""}
        </span>
      }
      pad
    >
      <Read n={past.length} at={at} set={setAt} text={hint} label="Tokens per day" cls="lifetime-heat">
        <div class="heat" aria-hidden="true">
          {past.map((d, i) => (
            <i
              data-l={d.level ?? 0}
              class={at === i ? "on" : ""}
              onPointerEnter={(e) => e.pointerType === "mouse" && setAt(i)}
              onClick={() => setAt(i)}
            />
          ))}
        </div>
      </Read>
      <p class="lifetime-foot">
        <span>{hint}</span>
        <span class="lifetime-scale">
          Fewer tokens
          <span class="heat" aria-hidden="true">
            {[0, 1, 2, 3, 4].map((l) => (
              <i data-l={l} />
            ))}
          </span>
          More
        </span>
      </p>
    </Box>
  );
}

export default function Lifetime() {
  const [life, setLife] = useState<Life | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => void loadLife().then(setLife, (e: Error) => setErr(e.message)), []);
  if (err) return <p class="lifetime-note bad">Lifetime usage could not load: {err}</p>;
  if (!life) return <p class="lifetime-note">Reading the events log…</p>;
  return (
    <dl class="lifetime-tiles">
      {tiles(life).map((t) => (
        <div>
          <dd>{t.value}</dd>
          <dt>{t.label}</dt>
          {t.hint && <dd class="h">{t.hint}</dd>}
        </div>
      ))}
    </dl>
  );
}
