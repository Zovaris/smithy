import { currentServer } from "../lib/auth";
/** host is the machine this tab talks to: a saved server's name, else this one. */
export const host = () => currentServer() || "This machine";
