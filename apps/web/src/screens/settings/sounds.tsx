// Sounds, in Settings: one switch for all, one for each kind with a button to hear it, and how loud.
import { useEffect, useState } from "preact/hooks";
import { Btn, Row, Switch } from "../../kit/kit";
import { fails } from "../../lib/notify";
import { DEFAULT, type Kind, KINDS, loadSounds, play, saveSounds, type Sounds as Choice } from "../../lib/sound";
import "./sounds.css";

const WORDS: Record<Kind, [string, string]> = {
  needs: ["Something needs you", "A question, or work to review"],
  done: ["Something finished", "A session, a merge or a plan"],
  failed: ["Something failed", "A session, a check or a run"],
  bot: ["A bot writes to you", "Its answer is ready in a chat"],
};

export default function Sounds() {
  const [s, set] = useState<Choice>(DEFAULT);
  useEffect(() => void loadSounds().then(set, fails("Could not load the sounds")), []);
  const save = (k: "on" | "volume" | Kind, v: boolean | number) => {
    const was = s;
    set({ ...s, [k]: v });
    void saveSounds(k, v).catch((e) => (set(was), fails("Could not save the sounds")(e)));
  };
  return (
    <section class="box" id="set-sounds">
      <h2>Sounds</h2>
      <div>
        <Row
          t="Play sounds"
          d="Not for the chat you are looking at"
          right={<Switch on={s.on} set={(v) => save("on", v)} label="Play sounds" />}
        />
        {s.on && (
          <Row
            t="Volume"
            right={
              <input
                class="sounds-vol"
                type="range"
                min={0}
                max={100}
                step={5}
                aria-label="Volume of the sounds"
                value={s.volume}
                onInput={(e) => set({ ...s, volume: Number(e.currentTarget.value) })}
                onChange={(e) => {
                  const v = Number(e.currentTarget.value);
                  save("volume", v);
                  play("done", v);
                }}
              />
            }
          />
        )}
        {s.on &&
          KINDS.map((k) => (
            <Row
              key={k}
              t={WORDS[k][0]}
              d={WORDS[k][1]}
              right={
                <>
                  <Btn k="g" i="play" label={`Hear it: ${WORDS[k][0].toLowerCase()}`} on={() => play(k, s.volume)} />
                  <Switch on={s[k]} set={(v) => save(k, v)} label={WORDS[k][0]} />
                </>
              }
            />
          ))}
      </div>
    </section>
  );
}
