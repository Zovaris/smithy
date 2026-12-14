import { loadSettings } from "./actions";

// The read-aloud voice: ui.voice, a voice name the browser lists, or "" for the system default.
// Read once from the daemon and kept here; the Settings row updates it as it saves.
let chosen = "";
let asked = false;

export function primeVoice() {
  if (asked) return;
  asked = true;
  loadSettings().then(
    (s) => (chosen = s.settings?.find((r) => r.key === "ui.voice")?.value ?? ""),
    () => (asked = false),
  );
}

export const keepVoice = (name: string) => ((chosen = name), (asked = true));

// voiceOf is the browser's voice named name, or null (the system default) when it is "" or gone.
export const voiceOf = (list: SpeechSynthesisVoice[], name = chosen) =>
  name ? (list.find((v) => v.name === name) ?? null) : null;

// voices lists the browser's voices; some browsers fill the list only after voiceschanged, and
// some never fire it, so an empty list settles after a short wait.
export function voices(): Promise<SpeechSynthesisVoice[]> {
  if (typeof speechSynthesis === "undefined") return Promise.resolve([]);
  const now = speechSynthesis.getVoices();
  if (now.length) return Promise.resolve(now);
  return new Promise((done) => {
    const end = () => (
      speechSynthesis.removeEventListener("voiceschanged", end),
      clearTimeout(t),
      done(speechSynthesis.getVoices())
    );
    const t = setTimeout(end, 1500);
    speechSynthesis.addEventListener("voiceschanged", end);
  });
}
