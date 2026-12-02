// The Automations page's two tabs, each with its own address: #/automations/<tab>.
export type Tab = "workflows" | "cron";
export const AUTOMATIONS_PATH = "/automations";
export const tabPath = (t: Tab) => AUTOMATIONS_PATH + "/" + t;

// tabIn is the Automations tab a location names: #/automations/<tab>, or the old #/workflows
// and #/cron.
export function tabIn(loc: string): Tab {
  const [head, sub] = loc.replace(/^#?\/?/, "").split("?")[0].split("/");
  return (head === "automations" ? sub : head) === "cron" ? "cron" : "workflows";
}

// canonical is the address an Automations location should be replaced by (old #/workflows and
// #/cron, a bare #/automations), or undefined when it already is one.
export function canonical(loc: string): string | undefined {
  const h = loc.replace(/^#?\/?/, "").split("?")[0].split("/")[0];
  if (h !== "automations" && h !== "workflows" && h !== "cron") return undefined;
  const p = tabPath(tabIn(loc));
  return "/" + loc.replace(/^#?\/?/, "").split("?")[0] === p ? undefined : p;
}
