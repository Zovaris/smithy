import { lazy, Suspense } from "preact/compat";
import type { Tool } from "../../lib/jump";

const Explorer = lazy(() => import("../files/explorer"));
const PRViewer = lazy(() => import("../pr/viewer"));
const CommitLog = lazy(() => import("../commits/log"));

// SessionTool is whichever session tool is open (lib/jump): /files, /pr or /commits, each its own
// chunk. A commit from /commits opens in the PR viewer (a pr tool with sha).
export default function SessionTool({ tool, dir, onClose }: { tool: Tool; dir?: string; onClose: () => void }) {
  return (
    <Suspense fallback={null}>
      {tool.kind === "pr" ? (
        <PRViewer
          key={tool.sha ?? ""}
          id={tool.id}
          dir={dir}
          at={tool.at}
          sha={tool.sha}
          back={tool.back}
          onClose={onClose}
        />
      ) : tool.kind === "commits" ? (
        <CommitLog id={tool.id} at={tool.at} onClose={onClose} />
      ) : (
        <Explorer
          key={tool.path + ":" + tool.line}
          id={tool.id}
          dir={dir}
          path={tool.path}
          line={tool.line}
          onClose={onClose}
        />
      )}
    </Suspense>
  );
}
