import "./scope.css";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/select.css";
import { useState } from "preact/hooks";
import { current, projectName, scopeAll, setScopeAll } from "../lib/scope";

// useScope is a project view's scope: all is every project; flip switches it for every view.
export function useScope(): [boolean, (all: boolean) => void] {
  const [all, set] = useState(scopeAll);
  return [all, (a: boolean) => (setScopeAll(a), set(a))];
}

// Scope is a project view's quiet header select: this project (named) or every project. With no
// current project there is nothing to narrow to, so it shows All projects, disabled.
export function Scope({
  all,
  onChange,
  label = "Scope",
}: {
  all: boolean;
  onChange: (all: boolean) => void;
  label?: string;
}) {
  const d = current();
  return (
    <Select
      className="quiet scope"
      ariaLabel={label}
      disabled={!d}
      value={!d || all ? "all" : "here"}
      onValueChange={(v) => onChange(v === "all")}
      options={[...(d ? [{ value: "here", label: projectName(d) }] : []), { value: "all", label: "All projects" }]}
    />
  );
}
