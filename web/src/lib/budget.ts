// Today's spend against auto.max_cost_per_day, from GET /v1/usage/budget: the TUI's
// "$x today · cap $y", shown wherever a run spends.
import { getJSON } from "./client";

export type Budget = { today: number; cap?: number };

export const loadBudget = () => getJSON<Budget>("/v1/usage/budget");

const usd = (n: number) => "$" + n.toFixed(2);

export function budgetText(b: Budget): { text: string; over: boolean } {
  const over = b.cap != null && b.today >= b.cap;
  const parts = [usd(b.today) + " today"];
  if (b.cap != null) parts.push("cap " + usd(b.cap));
  if (over) parts.push("reached");
  return { text: parts.join(" · "), over };
}
