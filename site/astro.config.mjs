// @ts-check
import { defineConfig, fontProviders } from "astro/config";
import { satteri } from "@astrojs/markdown-satteri";
import { guidesPlugin } from "./src/lib/guides.mjs";

// GitHub Pages of skkgsb/kingo-pod: https://skkgsb.github.io/kingo-pod/
// (Frank, 9 Dec 2026). A project page lives under the repo's name, hence
// the base.
export default defineConfig({
  site: "https://skkgsb.github.io",
  base: "/kingo-pod",
  trailingSlash: "always",

  // The code in the guides is shell lines, set in the site's own colors.
  markdown: { syntaxHighlight: false, processor: satteri({ mdastPlugins: [guidesPlugin] }) },

  // Fetched at build time and served from the site: a student's browser
  // asks no one else for them.
  fonts: [
    {
      provider: fontProviders.google(),
      name: "Atkinson Hyperlegible Next",
      cssVariable: "--sans",
      weights: ["400 800"],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["system-ui", "sans-serif"],
    },
    {
      provider: fontProviders.google(),
      name: "Atkinson Hyperlegible Mono",
      cssVariable: "--mono",
      weights: ["400 800"],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["ui-monospace", "Menlo", "monospace"],
    },
  ],
});
