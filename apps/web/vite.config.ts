import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    // Not Vite's usual 5173, so Togglenest runs beside the apps using it.
    port: 5180,
    strictPort: true,
    // The API is on /api of the same origin, as on AWS (ADR 0009). Locally
    // that's the gateway from deploy/compose (ADR 0004).
    proxy: { "/api": "http://localhost:8180" },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    testTimeout: 20_000,
    exclude: ["e2e/**", "node_modules/**"],
    // ADR 0011: at least 80% of lines and branches, generated code excluded.
    coverage: {
      include: ["src/**"],
      exclude: ["src/api/generated/**", "src/test/**", "src/main.tsx", "src/vite-env.d.ts", "**/*.test.*"],
      thresholds: { lines: 80, branches: 80 },
    },
  },
});
