// What stands behind the home, kept on this device: the glow of who you write to, a painting, lines, or nothing.
import { usePref } from "./prefs";
export type HomeBg = "glow" | "painting" | "lines" | "none";
export const HOME_BG: { v: HomeBg; label: string; hint: string }[] = [
  { v: "glow", label: "Glow", hint: "The light of the bot you are writing to" },
  { v: "painting", label: "Painting", hint: "A public-domain painting, printed in dots" },
  { v: "lines", label: "Lines", hint: "Contour lines that flow slowly" },
  { v: "none", label: "None", hint: "The plain ground" },
];
export const useHomeBg = (): HomeBg => {
  const v = usePref("home_bg", "glow");
  return HOME_BG.find((x) => x.v === v)?.v ?? "glow";
};
/** The forge at both sides of a chat burns while someone works. */
export const useFire = () => usePref("forge", "on") !== "off";
/** Who the home writes to: a bot's name, or "code". */
export const useTo = () => usePref("to", "smithy");
