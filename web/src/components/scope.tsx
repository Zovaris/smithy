import "./scope.css";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/segmented-control.css";
import { useState } from "preact/hooks";
import { current, projectName, scopeAll, setScopeAll } from "../lib/scope";

// useScope is a project view's scope: all is every project; flip switches it for every view.
export function useScope(): [boolean, (all: boolean) => void] {
  const [all, set] = useState(scopeAll);
  return [all, (a: boolean) => (setScopeAll(a), set(a))];
}

// Scope is the header switch of a project view: this project (named) or every project. With no
// current project there is nothing to narrow to, so it says so instead.
export function Scope({ all, onChange, label = "Scope" }: { all: boolean; onChange: (all: boolean) => void; label?: string }) {
  const d = current();
  if (!d) return <span class="scope-note">All projects</span>;
  return <SegmentedControl ariaLabel={label} value={all ? "all" : "here"} onValueChange={(v) => onChange(v === "all")} options={[{ value: "here", label: "This project · " + projectName(d) }, { value: "all", label: "All projects" }]} />;
}
