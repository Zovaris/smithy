// The argument each smithy command takes, as the composer's ghost text after the command chip:
// the same words as the TUI's argHints. Loaded once a message starts with `/`.
import { ACTIONS } from "./commands";
import "./args.css";

export const ARGS: Record<string, string> = {
  btw: "ask a side question…",
  answer: "your answer…",
  goal: "what done looks like, or clear",
  model: "model name",
  effort: "level, or off",
  theme: "theme name, light or dark",
  mode: "minimal, expandable or verbose",
  links: "TK-123, #12 or a PR url",
  run: "workflow [input=value]",
  set: "key value",
  unset: "key",
  key: "rm service",
  serve: "on or off",
  ask: "a sample question",
  handoff: "to agent, or a path",
  import: "agent to start it on",
};

// NEED are the commands that do nothing without their argument: Enter waits for it.
const NEED = ["btw", "answer"];

// SKILL is the ghost text after an installed skill: the TUI's skillHint.
export const SKILL = "add a message…";

// chip splits a message that starts with a smithy command or an installed skill into the name,
// the rest, and the hint to show while the rest is empty; null for anything else.
export function chip(t: string, skills: string[] = []) {
  const m = /^\/([\w-]+)(\s[\s\S]*)?$/.exec(t);
  if (!m) return null;
  const cmd = ACTIONS.some((a) => a.name === m[1]);
  if (!cmd && !skills.includes(m[1])) return null;
  const rest = m[2] ?? "",
    h = cmd ? (ARGS[m[1]] ?? "") : SKILL;
  return {
    cmd: "/" + m[1],
    rest,
    ghost: rest.trim() || !h ? "" : (rest ? "" : " ") + h,
    need: NEED.includes(m[1]),
    skill: !cmd,
  };
}
