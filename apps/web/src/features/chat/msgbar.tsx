// What you can do with an answer: copy it, keep it at hand, hear it, or continue in a copy from it.
// Then who said it, how long it took and when. A pin is kept on this device.
import { useEffect, useState } from "preact/hooks";
import { type Icon, I } from "../../kit/kit";
import { copyText } from "../../lib/copy";
import { clock } from "../../lib/turnmeta";
import { primeVoice, voiceOf } from "../../lib/voice";

const PINS = "smithy.pins";
const pins = (): string[] => {
  try {
    return JSON.parse(localStorage.getItem(PINS) ?? "[]");
  } catch {
    return [];
  }
};

type P = { id: string; text: string; who: string; took: string; tps: string; at: string; onFork?: () => void };
export function MsgBar({ id, text, who, took, tps, at, onFork }: P) {
  const [pinned, setPinned] = useState(() => pins().includes(id));
  const [talking, setTalking] = useState(false);
  const speech = typeof speechSynthesis !== "undefined";
  useEffect(() => void (speech && primeVoice()), []);
  const pin = () => {
    try {
      localStorage.setItem(PINS, JSON.stringify(pinned ? pins().filter((p) => p !== id) : [...pins(), id]));
    } catch {
      /* this page only */
    }
    setPinned(!pinned);
  };
  const say = () => {
    speechSynthesis.cancel();
    if (talking) return setTalking(false);
    const u = new SpeechSynthesisUtterance(text);
    u.voice = voiceOf(speechSynthesis.getVoices());
    u.onend = u.onerror = () => setTalking(false);
    setTalking(true);
    speechSynthesis.speak(u);
  };
  const act = (n: Icon, t: string, on: () => void, pressed?: boolean) => (
    <button type="button" class="ib s" aria-label={t} title={t} aria-pressed={pressed} onClick={on}>
      <I n={n} z={15} />
    </button>
  );
  return (
    <div class={pinned || talking ? "acts on" : "acts"}>
      {text && act("copy", "Copy", () => copyText(text))}
      {onFork && act("fork", "Continue in a copy from here", onFork)}
      {act("pin", pinned ? "Do not keep at hand" : "Keep at hand", pin, pinned)}
      {speech && text && act("sound", talking ? "Stop reading" : "Read aloud", say, talking)}
      <span class="t3">
        {[who, took, tps.replace(/ tok\/s avg$/, " tokens a second"), clock(at)].filter(Boolean).join(", ")}
      </span>
    </div>
  );
}
