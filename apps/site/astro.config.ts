import sitemap from "@astrojs/sitemap";
import { defineConfig } from "astro/config";

// The public site, togglenest.com: static pages, no server (ADR 0016).
export default defineConfig({
  site: "https://togglenest.com",
  integrations: [sitemap()],
  // Beside the web app's 5180.
  server: { port: 5190 },
  markdown: { shikiConfig: { theme: "github-dark-default" } },
});
