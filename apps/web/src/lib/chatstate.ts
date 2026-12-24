// What a chat keeps on this device while you move around: text not sent yet and its images, the notes
// on the diff that go with the next message, the questions left for later, and what is open beside it.
// All of it is by session, so nothing travels from one chat to another.
import { useEffect, useReducer } from "preact/hooks";
import type { Comment } from "./diff";
import { pref, setPref } from "./prefs";

export type Draft = { text: string; imgs: string[] };
type S = Pick<Storage, "getItem" | "setItem" | "removeItem">;
const ss = (): S | undefined => {
  try {
    return typeof sessionStorage === "undefined" ? undefined : sessionStorage;
  } catch {
    return undefined;
  }
};

const subs = new Set<() => void>();
const bump = () => subs.forEach((f) => f());
/** useChatState renders again when any of what is kept here changes. */
export function useChatState(): void {
  const [, tick] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    const f = () => tick(0);
    subs.add(f);
    return () => void subs.delete(f);
  }, []);
}

const KEY = "smithy.draft.";
const drafts = new Map<string, Draft>();
export function draftOf(id: string, store: S | undefined = ss()): Draft {
  let d = drafts.get(id);
  if (!d) {
    try {
      d = JSON.parse(store?.getItem(KEY + id) ?? "null") ?? undefined;
    } catch {
      /* what was kept cannot be read: start empty */
    }
    d = { text: d?.text ?? "", imgs: d?.imgs ?? [] };
    drafts.set(id, d);
  }
  return d;
}
export function setDraft(id: string, to: Partial<Draft>, store: S | undefined = ss()): Draft {
  const d = { ...draftOf(id, store), ...to };
  drafts.set(id, d);
  try {
    if (d.text || d.imgs.length) store?.setItem(KEY + id, JSON.stringify(d));
    else store?.removeItem(KEY + id);
  } catch {
    /* storage is full or blocked: it lasts this page only */
  }
  return d;
}

const notes = new Map<string, Comment[]>();
const none: Comment[] = [];
export const notesOf = (id: string): Comment[] => notes.get(id) ?? none;
export const addNote = (id: string, c: Comment) => (notes.set(id, [...notesOf(id), c]), bump());
export const dropNote = (id: string, c: Comment) => (
  notes.set(
    id,
    notesOf(id).filter((x) => x !== c),
  ),
  bump()
);
export const clearNotes = (id: string) => (notes.delete(id), bump());

const later = new Set<string>();
export const isLater = (decision: string) => later.has(decision);
export const setLater = (decision: string, on: boolean) => (later[on ? "add" : "delete"](decision), bump());

// beside is what is open next to the chat: whether the panel is, and which of its tabs. Two chats side
// by side leave no room for it, so there it opens over them only when it is asked for.
export const beside = { open: pref("rail", "") === "open", over: false, tab: "" };
export function showBeside(tab?: string) {
  if (tab) beside.tab = tab;
  if (!beside.open) setPref("rail", "open");
  beside.open = beside.over = true;
  bump();
}
export function closeBeside(keep = false) {
  beside.over = false;
  if (!keep) {
    beside.open = false;
    setPref("rail", "closed");
  }
  bump();
}
export const toggleBeside = (two = false) => ((two ? beside.over : beside.open) ? closeBeside(two) : showBeside());
