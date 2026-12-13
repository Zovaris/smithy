import type { Draft } from "../lib/workflows";

// blank is an empty New automation form: run now, or on a daily schedule when kind says so.
export const blank = (dir: string, kind = "now"): Draft => ({
  edit: false,
  name: "",
  prompt: "",
  agent: "",
  model: "",
  effort: "",
  dir,
  kind,
  when: { kind: "daily", at: "09:00" },
  repo: "",
});
