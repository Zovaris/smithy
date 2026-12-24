import { notify, notifyError } from "./notify";

/** copyText puts text on the clipboard and says so. */
export const copyText = (text: string): void =>
  void (
    navigator.clipboard ? navigator.clipboard.writeText(text) : Promise.reject(new Error("No clipboard here"))
  ).then(
    () => notify("Copied"),
    (e) => notifyError("Could not copy", e),
  );
