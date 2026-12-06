import { defineConfig } from "vitest/config";

// Only tests live here: the window runs web/'s app build (npm run build:app in web/).
export default defineConfig({ test: { include: ["test/**/*.test.ts"], environment: "node" } });
