// Find in a chat: which of its items say something, tool calls and shell output included.
import { argLine, type Item } from "./store";
import { toolName } from "./toolname";
import { turnText } from "./turnmeta";

/** textOf is everything an item says, what a search reads. */
export function textOf(it: Item): string {
  if (it.kind === "shell") return [it.x.cmd, ...it.x.lines.map((l) => l.text)].join("\n");
  if (it.kind !== "agent") return it.text;
  const tools = it.parts.flatMap((p) => (p.kind === "tools" ? p.tools : []));
  return [turnText(it), ...tools.map((t) => `${t.name} ${toolName(t.name)} ${argLine(t)}\n${t.output ?? ""}`)].join(
    "\n",
  );
}

/** hits are the places in items that hold q, oldest first; none for a blank q. */
export function hits(items: Item[], q: string): number[] {
  const s = q.trim().toLowerCase();
  return s ? items.flatMap((it, i) => (textOf(it).toLowerCase().includes(s) ? [i] : [])) : [];
}

/** transcript is the whole chat as text to paste elsewhere: who said what, without the tools. */
export function transcript(items: Item[], agent: string): string {
  return items
    .flatMap((it) => {
      if (it.kind === "you") return [`You: ${it.text}`];
      if (it.kind === "agent") return turnText(it) ? [`${agent}: ${turnText(it)}`] : [];
      return it.kind === "shell" ? [`$ ${it.x.cmd}`] : [it.text];
    })
    .join("\n\n");
}
