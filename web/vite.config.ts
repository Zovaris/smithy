import { defineConfig } from "vitest/config";
import preact from "@preact/preset-vite";

export default defineConfig({
  plugins: [preact()],
  resolve: {
    alias: {
      react: "preact/compat",
      "react-dom": "preact/compat",
      "react/jsx-runtime": "preact/jsx-runtime",
    },
  },
  build: {
    outDir: "../internal/web/dist/app",
    emptyOutDir: true,
    target: "es2022",
    cssCodeSplit: true,
    modulePreload: { polyfill: false },
    // Every lazy chunk's name rides in the first load's preload map, so only the pages and the
    // palette keep theirs; other chunks and all CSS are named by hash alone.
    rollupOptions: {
      output: {
        chunkFileNames: (c) => (/\/(screens\/[a-z]+|components\/palette)\.tsx$/.test(c.facadeModuleId ?? "") ? "assets/[name]-[hash].js" : "assets/[hash].js"),
        assetFileNames: "assets/[hash][extname]",
      },
    },
  },
  test: { environment: "node" },
});
