import type { IconName } from "@zovaris/sephiro/icon";
import { CORE } from "../kit/icons.gen";
import { REST } from "../kit/icons2.gen";

// The names the older screens use, over the same Lucide icons as kit/ui.
const P = {
  menu: REST.list,
  panel: REST.panel,
  plus: CORE.plus,
  archive: REST.archive,
  gear: CORE.settings,
  moon: CORE.moon,
  sun: CORE.sun,
  server: CORE.server,
  x: CORE.x,
  bot: CORE.bot,
  bolt: REST.bolt,
  msg: REST.chat,
  book: REST.book,
  grid: CORE.grid,
  plan: REST.list,
  chart: REST.chart,
  layers: REST.layers,
  clock: CORE.clock,
  term: CORE.terminal,
  inbox: CORE.inbox,
  gauge: REST.gauge,
  dots: REST.more,
  chev: CORE.fwd,
  search: CORE.search,
  updown: REST.sort,
  branch: REST.branch,
  pen: REST.edit,
};
export type ShellIcon = keyof typeof P;

export const I = ({ n, sm }: { n: ShellIcon; sm?: boolean }) => (
  <svg
    class={"i" + (sm ? " sm" : "")}
    viewBox="0 0 24 24"
    aria-hidden="true"
    dangerouslySetInnerHTML={{ __html: P[n] }}
  />
);

export { Mark } from "./mark";

// toolIcon picks an icon by what a tool does.
export function toolIcon(name: string): IconName {
  const n = name.toLowerCase();
  if (/edit|write|patch|apply|replace/.test(n)) return "pen";
  if (/bash|shell|exec|run|command/.test(n)) return "term";
  if (/grep|glob|search|find|ls/.test(n)) return "search";
  if (/fetch|web|http/.test(n)) return "globe";
  return "file";
}
