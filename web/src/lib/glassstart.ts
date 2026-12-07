// Loaded only in a glass window (target.ts): the material's styles and its upkeep.
import "../glass.css";
import { startGlass } from "./glass";
import { current } from "./theme";

void startGlass(window as Parameters<typeof startGlass>[0], document.documentElement, () => current() === "dark");
