// What the values of a setting are called where a person reads them. The setting keeps the value; a value
// that is not named here (a repo, a size, a model) reads as it is written.
const EVENTS: Record<string, string> = {
  pr_ready: "Pull request ready",
  blocked: "Work is blocked",
  stuck: "Work is stuck",
  decision: "A question for you",
  orchestrator_failed: "Unattended work failed",
  serve_down: "Serve stopped",
  cap_reached: "Daily limit reached",
  limited: "An agent hit its limit",
  spec_written: "Spec written",
  spec_failed: "Spec failed",
  pr_merged: "Pull request merged",
  ci_red: "Checks failed",
  report: "Weekly report",
};
const WORDS: Record<string, Record<string, string>> = {
  "notify.kinds": EVENTS,
  "watch.events": {
    checks: "Checks ended",
    merged: "Merged",
    closed: "Closed",
    conflict: "Conflict",
    review: "Review",
    comment: "Comment",
    push: "New commits",
    new: "New pull request",
    updated: "Edited",
  },
  "tend.watch": {
    prs: "Pull requests",
    issues: "Issues",
    actions: "Failed runs",
    base: "The base branch",
    alerts: "Security alerts",
    all: "Everything",
  },
  "auto.sources": { github: "GitHub", linear: "Linear", board: "The board" },
  "linear.states": {
    triage: "Triage",
    backlog: "Backlog",
    unstarted: "Not started",
    started: "Started",
    completed: "Done",
    canceled: "Canceled",
  },
  "tasks.location": { repo: "The repo", local: "This machine", board: "The board" },
  "tasks.commit": { ask: "Ask me", true: "Commit them", false: "Keep them out" },
  "tasks.ignore": { ask: "Ask me", gitignore: "In .gitignore", exclude: "Only in this clone" },
  "git.verify_signatures": { off: "Off", warn: "Warn", require: "Require" },
  "warden.merge": { ask: "Ask me", auto: "By itself", manual: "I do it" },
  "warden.cleanup": { auto: "By itself", ask: "Ask me" },
  "warden.mode": {
    "smelt fast": "Fast",
    "smelt normal": "Normal",
    "smelt full": "Full",
    plain: "No batch check",
  },
  "warden.worker_model": { route: "Picked per task", session: "The session's own" },
  "tend.daemon": { off: "Off", watch: "Watch", fix: "Fix" },
  "auto.mode": { labeled: "Only the ones you mark", all: "Every one" },
  "auto.merge": { manual: "I do it", auto: "By itself", main: "By itself, also into the default branch" },
  "agent.permissions": { default: "Its own default", bypass: "Everything" },
  "agent.effort": { low: "Low", medium: "Medium" },
  "btw.model": { session: "The session's own" },
  "daemon.mode": { attached: "While a window is open", linger: "For a while after", persistent: "Always" },
  "notify.style": { emoji: "With icons", plain: "Plain text" },
  "sessions.auto_archive": { off: "Never", "10d": "10 days", "30d": "30 days", "90d": "90 days" },
  "session.idle_compact": { off: "Never", "15m": "15 minutes", "30m": "30 minutes", "60m": "1 hour" },
  "session.auto_compact_percent": { "50": "50%", "60": "60%", "70": "70%", "80": "80%", "90": "90%" },
  "ui.images": { hover: "On hover", inline: "Shown" },
};
const of = (key: string) => WORDS[/^connect\.\w+\.kinds$/.test(key) ? "notify.kinds" : key];

/** word is what a value of a setting is called. */
export const word = (key: string, v: string): string => of(key)?.[v] ?? v;

const FREE = ["btw.model", "warden.worker_model", "sessions.auto_archive", "session.idle_compact"];
/** freeOf are the usual values of a setting that also takes one you write; undefined for any other. */
export const freeOf = (key: string): string[] | undefined => (FREE.includes(key) ? Object.keys(of(key)) : undefined);
