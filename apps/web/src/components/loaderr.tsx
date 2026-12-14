import { Button } from "@zovaris/sephiro/button";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/notice.css";
import { loadFailed } from "../lib/loaderr";

// LoadError sits where a failed read's content would be, under the page's own head, with a Retry.
export function LoadError({ what, err, onRetry }: { what: string; err: string; onRetry: () => void }) {
  return (
    <Notice variant="danger" role="alert">
      <span>{loadFailed(what, err)}</span>{" "}
      <Button size="sm" onClick={onRetry}>
        Retry
      </Button>
    </Notice>
  );
}
