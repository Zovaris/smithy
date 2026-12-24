import { Menu } from "@zovaris/sephiro/menu";
import "@zovaris/sephiro/css/menu.css";
import BotFace from "../../components/botface";
import { G } from "../../components/glyphs";
import { I } from "../../components/icons";
import { botPath, type BotNow } from "../../lib/bots";

const SHOWN = 3;

// SendTo is who the home's message goes to: a coding session ("") or a bot. The last bots used are
// at hand, the others in a menu.
export function SendTo({ bots, to, onTo }: { bots: BotNow[]; to: string; onTo: (name: string) => void }) {
  const near = [...bots].sort((a, b) => b.last.localeCompare(a.last)).slice(0, SHOWN);
  const cur = bots.find((b) => b.name === to);
  if (cur && !near.includes(cur)) near[near.length - 1] = cur;
  const rest = bots.filter((b) => !near.includes(b));
  const chip = (name: string, body: preact.ComponentChildren, title: string) => (
    <button
      type="button"
      role="radio"
      aria-checked={to === name}
      class="to-chip"
      title={title}
      onClick={() => onTo(name)}
    >
      {body}
    </button>
  );
  return (
    <div class="to">
      <span class="to-l" id="to-l">
        To
      </span>
      <div class="to-r" role="radiogroup" aria-labelledby="to-l">
        {chip(
          "",
          <>
            <I n="term" />
            Coding session
          </>,
          "Start a session with an agent",
        )}
        {near.map((b) =>
          chip(
            b.name,
            <>
              <BotFace name={b.name} size={20} />
              {b.name}
            </>,
            b.about || b.name,
          ),
        )}
      </div>
      {!!rest.length && (
        <Menu
          label="More bots"
          asChild
          trigger={
            <button type="button" class="to-chip rest">
              {rest.length} more
              <G n="down" />
            </button>
          }
          items={[
            ...rest
              .slice(0, 12)
              .map((b) => ({ value: b.name, label: b.name, icon: <BotFace name={b.name} size={16} /> })),
            { separator: true },
            { value: "*all", label: "All bots…" },
          ]}
          onSelect={(v) => (v === "*all" ? void (location.hash = "#" + botPath()) : onTo(v))}
        />
      )}
    </div>
  );
}
