import { lazy, Suspense } from "preact/compat";

// The page loads in a second step so the first load lists none of its chunks.
const Page = lazy(() => import("./cronpage"));

export default function Scheduled() {
  return <Suspense fallback={null}><Page /></Suspense>;
}
