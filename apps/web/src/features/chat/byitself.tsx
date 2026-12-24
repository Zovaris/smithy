import { itself } from "../../lib/bots";
import { useLive } from "../../lib/live";
import "./byitself.css";

// ByItself is a message no person wrote: what brought the bot here, and what it was told when opened.
export default function ByItself({ by, text }: { by: string; text: string }) {
  const { store } = useLive();
  const note = /^- (.+)$/m.exec(text)?.[1];
  return (
    <details class="by-itself">
      <summary>
        {itself(by, store.sessions)}
        {by === "wake" && note ? ": " + note : ""}
      </summary>
      <pre>{text}</pre>
    </details>
  );
}
