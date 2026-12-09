import { defineConfig } from "vitest/config";

// Only tests live here: the window runs apps/web/'s app build (npm run build:app in apps/web/).
export default defineConfig({ test: { include: ["test/**/*.test.ts"], environment: "node" } });
