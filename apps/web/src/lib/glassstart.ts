// Loaded only in a glass window (target.ts): the material's styles and its upkeep.
import "../glass.css";
import { applyLevel, levelOf, startGlass } from "./glass";
import { loadSettings } from "./actions";
import { current } from "./theme";

applyLevel(levelOf(null));
void loadSettings().then(
  (s) => applyLevel(levelOf(s)),
  () => {},
);
void startGlass(window as Parameters<typeof startGlass>[0], document.documentElement, () => current() === "dark");
