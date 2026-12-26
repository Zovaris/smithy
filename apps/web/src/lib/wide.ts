import { useEffect, useState } from "preact/hooks";

/** useWide is whether the window has the room of a computer, not of a phone (720px and less in the style sheets). */
export function useWide(): boolean {
  const [wide, set] = useState(() => innerWidth > 720);
  useEffect(() => {
    const size = () => set(innerWidth > 720);
    addEventListener("resize", size);
    return () => removeEventListener("resize", size);
  }, []);
  return wide;
}
