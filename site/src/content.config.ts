import { defineCollection, z } from "astro:content";
import { glob } from "astro/loaders";

// Filled by scripts/sync-docs.mjs from ../docs, the one source.
const guides = defineCollection({
  loader: glob({ pattern: "*.md", base: "./src/content/guides" }),
  schema: z.object({ title: z.string() }),
});

export const collections = { guides };
