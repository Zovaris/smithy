// The daemon's background services the header and Settings switch: auto (serve picks up work
// on its own) and tend (off, watch or fix the PRs sessions open). GET /v1/services answers both;
// a daemon without it (404) hides the controls. One shared copy keeps every switch in step.
import { useEffect, useState } from "preact/hooks";
import { api } from "./auth";
import type { Services } from "./api.gen";
import { send } from "./client";

export type TendMode = "off" | "watch" | "fix";
export type { Services };
export const TEND_MODES: TendMode[] = ["off", "watch", "fix"];
export const OFFERED = "tend.offered";

// serviceLabel is the header pill's one short state: Manual when nothing runs on its own.
export function serviceLabel(auto: boolean, mode: TendMode): string {
  const tend = mode === "off" ? "" : mode === "watch" ? "Watch" : "Fix";
  if (auto) return tend ? "Auto · " + tend : "Auto";
  return tend || "Manual";
}

let cur: Services | null = null;
const subs = new Set<(s: Services | null) => void>();
const put = (s: Services | null) => ((cur = s), subs.forEach((f) => f(s)));

// loadServices reads GET /v1/services; a 404 (or any failure) leaves null: no controls.
export async function loadServices(): Promise<Services | null> {
  const r = await api("/v1/services").catch(() => null);
  put(r && r.ok ? await r.json().catch(() => null) : null);
  return cur;
}

// setAuto and setTend change one service and show the change at once; a failure puts it back.
export async function setAuto(enabled: boolean) {
  const was = cur;
  if (cur) put({ ...cur, auto: { ...cur.auto, enabled } });
  try {
    await send("PUT", "/v1/auto", { enabled });
  } catch (e) {
    put(was);
    throw e;
  }
}

export async function setTend(mode: TendMode) {
  const was = cur;
  if (cur) put({ ...cur, tend: { ...cur.tend, mode } });
  try {
    await send("PUT", "/v1/tend", { mode });
  } catch (e) {
    put(was);
    throw e;
  }
}

export function useServices(): Services | null {
  const [s, setS] = useState(cur);
  useEffect(() => {
    subs.add(setS);
    if (!cur) loadServices();
    return () => void subs.delete(setS);
  }, []);
  return s;
}

// shouldOffer: a session has a PR, tend is off and the offer was never answered.
export const shouldOffer = (s: Services | null, hasPR: boolean, offered: string | undefined) =>
  !!s && hasPR && s.tend.mode === "off" && offered !== "true";
