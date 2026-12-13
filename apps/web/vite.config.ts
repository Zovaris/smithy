import { defineConfig } from "vitest/config";
import preact from "@preact/preset-vite";

// appCSP is the app build's own policy (the daemon's web.CSP covers only the page it serves): its
// daemon is on another origin. connect-src lists only the targets: SMITHY_APP_TARGETS (comma list
// of https origins) for a hosted PWA that serves known daemons, else any https/wss daemon, and
// http only on localhost.
export function appCSP(targets = ""): string {
  const list = targets
    .split(",")
    .map((t) => t.trim().replace(/\/+$/, ""))
    .filter(Boolean);
  for (const t of list)
    if (!/^https:\/\/[^/*?#]+$/.test(t)) throw new Error(`SMITHY_APP_TARGETS: ${t} is not an https origin`);
  const connect = list.length
    ? list.flatMap((t) => [t, t.replace(/^https:/, "wss:")]).join(" ")
    : "https: wss: http://localhost:* http://127.0.0.1:* ws://localhost:* ws://127.0.0.1:*";
  return `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self' ${connect}; object-src 'none'; base-uri 'none'; form-action 'self'`;
}

// --mode app is the bundled build for the desktop shell and the detached PWA: relative asset URLs
// (it is served from any path or from disk), its own CSP, and its own output folder.
export default defineConfig(({ mode }) => ({
  base: mode === "app" ? "./" : "/",
  plugins: [
    preact(),
    {
      name: "app-csp",
      transformIndexHtml: (html: string) =>
        mode === "app"
          ? html.replace(
              "<head>",
              `<head>\n    <meta http-equiv="Content-Security-Policy" content="${appCSP((globalThis as unknown as { process: { env: Record<string, string | undefined> } }).process.env.SMITHY_APP_TARGETS)}" />`,
            )
          : html,
    },
  ],
  resolve: {
    alias: {
      react: "preact/compat",
      "react-dom": "preact/compat",
      "react/jsx-runtime": "preact/jsx-runtime",
    },
  },
  build: {
    outDir: mode === "app" ? "dist-app" : "../cli/internal/surface/web/dist/app",
    emptyOutDir: true,
    target: "es2022",
    cssCodeSplit: true,
    modulePreload: { polyfill: false },
    // Every lazy chunk's name rides in the first load's preload map, so only the pages and the
    // palette keep theirs; other chunks and all CSS are named by a 7-character hash alone (the
    // shortest rolldown allows for this many chunks).
    rollupOptions: {
      output: {
        chunkFileNames: (c) =>
          /\/(screens\/[a-z]+|components\/palette)\.tsx$/.test(c.facadeModuleId ?? "")
            ? "assets/[name]-[hash].js"
            : "assets/[hash:7].js",
        assetFileNames: "assets/[hash:7][extname]",
      },
    },
  },
  test: { environment: "node" },
}));
