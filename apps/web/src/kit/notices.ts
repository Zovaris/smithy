// The notices on screen, newest first (toasts.tsx draws them). lib/notify is what the app calls.
import type { Icon } from "./ui";
export type Toast = {
  id: number;
  k: "ok" | "warn" | "fail" | "load" | "news";
  t: string;
  d?: string;
  // Who it is about: a bot's or an agent's picture, and the tile in the row it comes out of.
  bot?: string;
  agent?: string;
  tile?: string;
  icon?: Icon;
  act?: [string, () => void];
  // How long it stays; 0 keeps it until it is closed.
  ms?: number;
};
export const toasts: Toast[] = [];
const subs = new Set<() => void>();
const bump = () => subs.forEach((f) => f());
export const onToasts = (f: () => void) => (subs.add(f), () => void subs.delete(f));
let n = 1;
export function toast(x: Omit<Toast, "id">): number {
  // The same words again keep one notice, with its clock started over.
  const same = toasts.find((t) => t.t === x.t && t.d === x.d && t.k === x.k);
  if (same) untoast(same.id);
  const id = n++;
  toasts.unshift({ id, ...x });
  toasts.splice(6);
  bump();
  return id;
}
export function untoast(id: number): void {
  const i = toasts.findIndex((t) => t.id === id);
  if (i >= 0) (toasts.splice(i, 1), bump());
}
/** swap turns a notice into another in place: what was in progress becomes its result. */
export function swap(id: number, x: Omit<Toast, "id">): void {
  const i = toasts.findIndex((t) => t.id === id);
  if (i < 0) return void toast(x);
  toasts[i] = { id, ...x };
  bump();
}
