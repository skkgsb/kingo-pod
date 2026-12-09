// @ts-check
import { defineConfig, fontProviders } from "astro/config";

// GitHub Pages of skkgsb/kingo-pod: https://skkgsb.github.io/kingo-pod/
// (Frank, 9 Dec 2026). A project page lives under the repo's name, hence
// the base.
export default defineConfig({
  site: "https://skkgsb.github.io",
  base: "/kingo-pod",
  trailingSlash: "always",

  // The code in the guides is shell lines, set in the site's own colors.
  markdown: { syntaxHighlight: false },

  // Fetched at build time and served from the site: a student's browser
  // asks no one else for them.
  fonts: [
    {
      provider: fontProviders.google(),
      name: "Atkinson Hyperlegible Next",
      cssVariable: "--font-sans",
      weights: [400, 600, 800],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["system-ui", "sans-serif"],
    },
    {
      provider: fontProviders.google(),
      name: "Atkinson Hyperlegible Mono",
      cssVariable: "--font-mono",
      weights: [400, 600, 800],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["ui-monospace", "Menlo", "monospace"],
    },
  ],
});
