import { Button } from "@zovaris/sephiro/button";
import { CopyButton } from "@zovaris/sephiro/copy-button";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/copy-button.css";
import "@zovaris/sephiro/css/empty-state.css";
import type { ComponentChildren } from "preact";
import "./empty.css";

// Empty is every empty state: what is missing, one primary action here, and the same step as one
// command to copy for a terminal.
export function Empty({
  title,
  children,
  action,
  onAction,
  command,
}: {
  title: string;
  children?: ComponentChildren;
  action: string;
  onAction: () => void;
  command: string;
}) {
  return (
    <EmptyState
      className="empty"
      compact
      title={title}
      description={
        <>
          {children}
          <span class="empty-cmd">
            <code class="mono">{command}</code>
            <CopyButton variant="outline" size="sm" text={command} label={"Copy " + command} />
          </span>
        </>
      }
      action={
        <Button variant="primary" size="sm" onClick={onAction}>
          {action}
        </Button>
      }
    />
  );
}
