// How a tool call reads to a person: the tool's name, and what the agent does with it.
import { argLine, type Item, type Tool } from "./store";

const MCP = /mcp__(.+?)__([\w-]+)/g;

/** toolName is a tool's name without the machine's spelling: "mcp__smithy__bot" is "smithy: bot". */
export const toolName = (name: string): string =>
  name.replace(MCP, (_, server: string, tool: string) => `${server}: ${tool}`.replace(/_+/g, " "));

/** toolArg is the argument beside the name; a search for tools names them the same way. */
export const toolArg = (t: Tool): string =>
  toolName(argLine(t).replace(/^select:/, "")).replace(/,(?=\S)/g, t.name === "ToolSearch" ? ", " : ",");

const VERB: [RegExp, string][] = [
  [/^(read|view|notebookread)$/i, "Reading"],
  [/^(edit|multiedit|write|notebookedit|patch|apply_patch)$/i, "Editing"],
  [/^(bash|shell|exec|exec_command|local_shell)$/i, "Running"],
  [/^(grep|glob|search|list|ls|toolsearch|websearch)$/i, "Looking for"],
  [/^webfetch$/i, "Opening"],
];
const MOST = 60;

/** doing is the last call of the turn that runs, as "Reading README.md"; "" before its first call. */
export function doing(items: Item[] | undefined): string {
  const it = items?.at(-1);
  if (it?.kind !== "agent") return "";
  const t = it.parts.flatMap((p) => (p.kind === "tools" ? p.tools : [])).at(-1);
  if (!t) return "";
  const verb = VERB.find(([r]) => r.test(t.name))?.[1];
  const arg = toolArg(t).trim().split("\n")[0];
  if (!verb || !arg) return "Using " + toolName(t.name);
  const what = verb === "Reading" || verb === "Editing" ? (arg.replace(/\/+$/, "").split("/").pop() ?? arg) : arg;
  return `${verb} ${what.length > MOST ? what.slice(0, MOST - 1).trimEnd() + "…" : what}`;
}
