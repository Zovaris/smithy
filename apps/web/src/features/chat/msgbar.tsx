import { useEffect, useState } from "preact/hooks";
import { G } from "../../components/glyphs";
import { notify } from "../../lib/notify";
import { clock } from "../../lib/turnmeta";
import { primeVoice, voiceOf } from "../../lib/voice";
import "./msgbar.css";

const PINS = "smithy.pins";
const pins = (): string[] => {
  try {
    return JSON.parse(localStorage.getItem(PINS) ?? "[]");
  } catch {
    return [];
  }
};

// MsgBar is the row under an answer: copy, pin, read aloud (when the browser speaks) and fork from
// here as quiet icons, then agent · model · duration · tok/s · time, muted. It shows on hover or
// focus of its answer, and stays while pinned or read aloud. Read aloud speaks in ui.voice. A pin is kept on this device.
export function MsgBar({
  id,
  text,
  who,
  took,
  tps,
  at,
  onFork,
}: {
  id: string;
  text: string;
  who: string;
  took: string;
  tps: string;
  at: string;
  onFork?: () => void;
}) {
  const [pinned, setPinned] = useState(() => pins().includes(id));
  const [talking, setTalking] = useState(false);
  const speech = typeof speechSynthesis !== "undefined";
  useEffect(() => void (speech && primeVoice()), []);
  const copy = () =>
    navigator.clipboard?.writeText(text).then(
      () => void notify("Copied."),
      () => void notify("Could not copy."),
    );
  const pin = () => {
    const next = pinned ? pins().filter((p) => p !== id) : [...pins(), id];
    try {
      localStorage.setItem(PINS, JSON.stringify(next));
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
  return (
    <div class={"msgbar" + (pinned || talking ? " on" : "")}>
      <button class="mb" aria-label="Copy" title="Copy" onClick={copy} disabled={!text}>
        <G n="copy" />
      </button>
      <button
        class="mb"
        aria-label={pinned ? "Unpin" : "Pin"}
        title={pinned ? "Unpin" : "Pin"}
        aria-pressed={pinned}
        onClick={pin}
      >
        <G n="pin" />
      </button>
      {speech && (
        <button
          class="mb"
          aria-label={talking ? "Stop reading" : "Read aloud"}
          title={talking ? "Stop reading" : "Read aloud"}
          aria-pressed={talking}
          onClick={say}
          disabled={!text}
        >
          <G n="speak" />
        </button>
      )}
      {onFork && (
        <button
          class="mb"
          aria-label="Fork from here"
          title="Fork from here: a new session with the conversation up to this answer"
          onClick={onFork}
        >
          <G n="fork" />
        </button>
      )}
      <span class="mbm">{[who, took, tps, clock(at)].filter(Boolean).join(" · ")}</span>
    </div>
  );
}
