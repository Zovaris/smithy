// Every page by its name and icon: the bar's grid, the search and the phone's menu read this list.
import type { Icon } from "../kit/ui";
import type { Page } from "../lib/router";
export const PAGES: [Page, string, Icon][] = [
  ["decisions", "Decisions", "inbox"],
  ["sessions", "Sessions", "chat"],
  ["bots", "Bots", "bot"],
  ["projects", "Projects", "folder"],
  ["board", "Board", "board"],
  ["plans", "Plans", "layers"],
  ["automations", "Automations", "clock"],
  ["memory", "Memory", "book"],
  ["agents", "Agents", "terminal"],
  ["skills", "Skills", "spark"],
  ["tools", "Tools", "tool"],
  ["apps", "Apps", "plug"],
  ["stats", "Stats", "chart"],
  ["usage", "Usage", "gauge"],
  ["bench", "Bench", "check"],
  ["setup", "Settings", "settings"],
];
