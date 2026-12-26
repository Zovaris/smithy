// Offline shell plus Web Push. Shell: the app page and its hashed assets. API calls (/v1/), anything with a
// query string (tokens), non-GET requests and other origins go straight to the network. Paths are
// relative to the worker's own folder: "/" on the daemon, wherever the detached PWA is hosted.
const CACHE = "smithy-shell-v8";
const SHELL = new URL("./", self.location.href).pathname;
const STATIC = /^(assets\/[^/]+|favicon\.svg|icon-\d+\.png|apple-touch-icon\.png)$/;

self.addEventListener("install", (e) => {
  self.skipWaiting();
  e.waitUntil(caches.open(CACHE).then((c) => c.add(SHELL)));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches
      .keys()
      .then((ks) => Promise.all(ks.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

// keep saves the page. One that changed is another build's: the files of the old one go.
async function keep(res) {
  const c = await caches.open(CACHE);
  const [old, had] = [await c.match(SHELL), await c.keys()];
  const text = await res.clone().text();
  if (old && (await old.text()) !== text)
    await Promise.all(had.filter((r) => !text.includes(new URL(r.url).pathname.slice(SHELL.length))).map((r) => c.delete(r)));
  await c.put(SHELL, res);
}

self.addEventListener("fetch", (e) => {
  const r = e.request;
  if (r.method !== "GET") return;
  const u = new URL(r.url);
  if (u.origin !== self.location.origin || !u.pathname.startsWith(SHELL) || u.pathname.startsWith("/v1/")) return;
  if (r.mode === "navigate") {
    e.respondWith(
      fetch(r)
        .then((res) => {
          if (res.ok && !u.search) e.waitUntil(keep(res.clone()));
          return res;
        })
        .catch(() => caches.match(SHELL).then((m) => m || Response.error())),
    );
    return;
  }
  if (u.search || !STATIC.test(u.pathname.slice(SHELL.length))) return;
  e.respondWith(
    caches.match(r).then(
      (m) =>
        m ||
        fetch(r).then((res) => {
          if (res.ok) {
            const copy = res.clone();
            caches.open(CACHE).then((c) => c.put(r, copy));
          }
          return res;
        }),
    ),
  );
});

// Web Push from a daemon: {server, kind, title, session, decision, tag}, never message text. A click
// focuses an open smithy window (or opens one) on the decision, else the session, else Decisions.
const KIND = { decision: "Decision", pr_ready: "PR ready", blocked: "Blocked", ci_red: "CI red", pr_merged: "Merged", spec_written: "Spec written", spec_failed: "Spec failed" };

const APPLE = /AppleWebKit/.test(self.navigator?.userAgent ?? "") && !/Chrome|Chromium/.test(self.navigator?.userAgent ?? "");

function target(d) {
  if (d.session && !d.decision) return SHELL + "#/s/" + encodeURIComponent(d.session);
  return SHELL + "#/decisions";
}

self.addEventListener("push", (e) => {
  let d = {};
  try {
    d = e.data ? e.data.json() : {};
  } catch {}
  const title = (d.title || KIND[d.kind] || "smithy") + (d.server ? " · " + d.server : "");
  const body = d.title ? KIND[d.kind] || "" : "";
  e.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then(async (ws) => {
      // The page you are looking at says it itself, and an open one makes its own sound. Safari ends a
      // subscription whose push shows nothing, so there it shows and goes at once.
      const seen = ws.some((c) => c.focused);
      if (seen && !APPLE) return;
      const tag = d.tag || "smithy";
      await self.registration.showNotification(title, { body, tag, silent: ws.length > 0, icon: SHELL + "icon-192.png", badge: SHELL + "icon-192.png", data: { url: target(d) } });
      if (seen) (await self.registration.getNotifications({ tag })).forEach((n) => n.close());
    }),
  );
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const url = new URL((e.notification.data && e.notification.data.url) || SHELL, self.location.href);
  e.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((ws) => {
      const w = ws.find((c) => new URL(c.url).origin === url.origin);
      if (w) return w.focus().then(() => w.navigate(url.href)).catch(() => self.clients.openWindow(url.href));
      return self.clients.openWindow(url.href);
    }),
  );
});
