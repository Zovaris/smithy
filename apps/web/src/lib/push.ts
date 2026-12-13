// Web Push for this device: the daemon's VAPID key, the browser's subscription, and the daemon's
// copy of it. Loaded with Settings only, never on the first load.
import { getJSON, send } from "./client";

export type PushState = "unsupported" | "denied" | "off" | "on";

type Env = { nav: Navigator; win: typeof globalThis };

const env = (): Env => ({ nav: navigator, win: globalThis });

export function supported({ nav, win }: Env = env()): boolean {
  return "serviceWorker" in nav && "PushManager" in win && "Notification" in win;
}

// keyBytes turns a base64url VAPID public key into the bytes pushManager.subscribe wants.
export function keyBytes(b64: string): Uint8Array {
  const s = atob(b64.replace(/-/g, "+").replace(/_/g, "/") + "=".repeat((4 - (b64.length % 4)) % 4));
  return Uint8Array.from(s, (c) => c.charCodeAt(0));
}

// deviceName is a short label for `smithy push list`: the browser and the OS.
export function deviceName(ua: string): string {
  const b = /Edg\//.test(ua)
    ? "Edge"
    : /Firefox\//.test(ua)
      ? "Firefox"
      : /Chrome\//.test(ua)
        ? "Chrome"
        : /Safari\//.test(ua)
          ? "Safari"
          : "Browser";
  const os = /iPhone|iPad/.test(ua)
    ? "iOS"
    : /Android/.test(ua)
      ? "Android"
      : /Mac OS X/.test(ua)
        ? "macOS"
        : /Windows/.test(ua)
          ? "Windows"
          : /Linux/.test(ua)
            ? "Linux"
            : "";
  return os ? `${b} on ${os}` : b;
}

const registration = () => navigator.serviceWorker.ready;

export async function pushState(): Promise<PushState> {
  if (!supported()) return "unsupported";
  if (Notification.permission === "denied") return "denied";
  const reg = await navigator.serviceWorker.getRegistration();
  const sub = await reg?.pushManager.getSubscription();
  return sub ? "on" : "off";
}

// turnOn asks for permission (call it from a click), subscribes and registers with the daemon.
export async function turnOn(): Promise<PushState> {
  if (!supported()) return "unsupported";
  if ((await Notification.requestPermission()) !== "granted")
    return Notification.permission === "denied" ? "denied" : "off";
  const { key } = await getJSON<{ key: string }>("/v1/push/key");
  const reg = await registration();
  let sub = await reg.pushManager.getSubscription();
  if (sub && !sameKey(sub, key)) {
    await sub.unsubscribe();
    sub = null;
  }
  sub ??= await reg.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: keyBytes(key) as BufferSource,
  });
  const j = sub.toJSON();
  await send("POST", "/v1/push/subscriptions", {
    endpoint: j.endpoint,
    p256dh: j.keys?.p256dh,
    auth: j.keys?.auth,
    name: deviceName(navigator.userAgent),
  });
  return "on";
}

function sameKey(sub: PushSubscription, key: string): boolean {
  const k = sub.options.applicationServerKey;
  if (!k) return false;
  const a = new Uint8Array(k),
    b = keyBytes(key);
  return a.length === b.length && a.every((x, i) => x === b[i]);
}

export async function turnOff(): Promise<PushState> {
  const reg = await navigator.serviceWorker.getRegistration();
  const sub = await reg?.pushManager.getSubscription();
  if (sub) {
    await send("DELETE", "/v1/push/subscriptions", { endpoint: sub.endpoint }).catch(() => {});
    await sub.unsubscribe();
  }
  return "off";
}
