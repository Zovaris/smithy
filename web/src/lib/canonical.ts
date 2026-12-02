import { AUTOMATIONS_PATH, route, type Tab } from "./router";

// canonical is the address a location should be replaced by (old #/workflows and #/cron, a bare
// #/automations), or undefined when it already is one.
export function canonical(loc: string): string | undefined {
  const v = route(loc);
  if (v.name !== "automations") return undefined;
  const p = AUTOMATIONS_PATH + "/" + (v as { tab: Tab }).tab;
  return loc.split("?")[0] === p ? undefined : p;
}
