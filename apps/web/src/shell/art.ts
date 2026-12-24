// The paintings: the desktop app carries all of them; a browser gets three from the daemon.
import { artBytes, ART_COUNT, isDesktop } from "../lib/homeart";
import a0 from "../../../desktop/src-tauri/resources/art/0.jpg?url";
import a7 from "../../../desktop/src-tauri/resources/art/7.jpg?url";
import a13 from "../../../desktop/src-tauri/resources/art/13.jpg?url";

const WEB: Record<number, string> = { 0: a0, 7: a7, 13: a13 };
type Shell = { __TAURI__?: { core?: { invoke?: (cmd: string, args?: object) => Promise<unknown> } } };
const invoke = () => (isDesktop(window) ? (window as Shell).__TAURI__?.core?.invoke : undefined);

/** arts is the number of every painting this page can show. */
export const arts = (): number[] =>
  invoke() ? Array.from({ length: ART_COUNT }, (_, i) => i) : Object.keys(WEB).map(Number);

export async function loadArt(n: number): Promise<ImageBitmap> {
  const call = invoke();
  const blob = call
    ? new Blob([artBytes(await call("home_art", { n }))], { type: "image/jpeg" })
    : await (await fetch(WEB[n] ?? a0)).blob();
  return createImageBitmap(blob);
}
