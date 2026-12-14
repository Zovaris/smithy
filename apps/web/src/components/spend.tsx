import { useEffect, useState } from "preact/hooks";
import { budgetText, loadBudget, type Budget } from "../lib/budget";

// Spend is the small "$x today · cap $y" line for any place a run spends (New session, Usage,
// Bench, Cron); nothing while it loads or when the daemon can't say.
export function Spend({ className = "" }: { className?: string }) {
  const [b, setB] = useState<Budget | null>(null);
  useEffect(() => void loadBudget().then(setB, () => setB(null)), []);
  if (!b) return null;
  const { text, over } = budgetText(b);
  return (
    <span
      class={"spend small " + (over ? "over " : "t3 ") + className}
      title="Reported agent spend today against auto.max_cost_per_day"
    >
      {text}
    </span>
  );
}
