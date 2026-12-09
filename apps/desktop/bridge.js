// The window's transport (ADR 0024): fetch and WebSocket through Tauri's http and
// websocket plugins, so the daemon sees a native client (no Origin, no CORS). The web app picks it
// up as window.__SMITHY_TRANSPORT__ (apps/web/src/lib/target.ts). Plain script: the shell runs it
// before the page, from src-tauri/src/lib.rs.
(function (w) {
  var T = w.__TAURI__;
  if (!T || !T.http || !T.websocket) return;

  function fetch(input, init) {
    var h = new Headers((init && init.headers) || undefined);
    // An empty Origin tells the http plugin to send none (its unsafe-headers feature).
    h.set("Origin", "");
    return T.http.fetch(input, Object.assign({}, init, { headers: h }));
  }

  function PluginSocket(url) {
    var self = this;
    self.url = url;
    self.readyState = 0;
    self.onopen = self.onmessage = self.onclose = self.onerror = null;
    var down = function (code, reason) {
      if (self.readyState === 3) return;
      self.readyState = 3;
      if (self.onclose) self.onclose({ code: code || 1006, reason: reason || "", wasClean: !!code });
    };
    self._down = down;
    // The plugin's global is the WebSocket class itself (api-iife.js), not a module.
    T.websocket.connect(url).then(
      function (ws) {
        self._ws = ws;
        ws.addListener(function (m) {
          if (m && m.type === "Text") {
            if (self.onmessage) self.onmessage({ data: m.data });
          } else if (m && m.type === "Binary") {
            if (self.onmessage) self.onmessage({ data: new Uint8Array(m.data).buffer });
          } else if (!m || (m.type !== "Ping" && m.type !== "Pong")) {
            down(m && m.type === "Close" && m.data ? m.data.code : 1006, m && m.data ? m.data.reason : "");
          }
        });
        if (self.readyState === 3) return ws.disconnect().catch(function () {});
        self.readyState = 1;
        if (self.onopen) self.onopen({});
      },
      function (e) {
        if (self.onerror) self.onerror({ error: e });
        down(1006, String(e));
      },
    );
  }
  PluginSocket.CONNECTING = 0;
  PluginSocket.OPEN = 1;
  PluginSocket.CLOSING = 2;
  PluginSocket.CLOSED = 3;
  PluginSocket.prototype.send = function (data) {
    if (this.readyState !== 1) throw new Error("WebSocket is not open");
    this._ws.send(data).catch(function () {});
  };
  PluginSocket.prototype.close = function () {
    var ws = this._ws;
    this._down(1000, "");
    if (ws) ws.disconnect().catch(function () {});
  };

  w.__SMITHY_TRANSPORT__ = { fetch: fetch, WebSocket: PluginSocket };
})(window);
