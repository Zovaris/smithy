import { lazy, Suspense } from "preact/compat";
import type { Tool } from "../../lib/jump";

const Explorer = lazy(() => import("./explorer"));
const PRViewer = lazy(() => import("../pr/viewer"));

// SessionTool is whichever session tool is open (lib/jump): /files or /pr, each its own chunk.
export default function SessionTool({ tool, dir, onClose }: { tool: Tool; dir?: string; onClose: () => void }) {
  return (
    <Suspense fallback={null}>
      {tool.kind === "pr" ? <PRViewer id={tool.id} dir={dir} at={tool.at} onClose={onClose} /> : <Explorer key={tool.path + ":" + tool.line} id={tool.id} dir={dir} path={tool.path} line={tool.line} onClose={onClose} />}
    </Suspense>
  );
}
