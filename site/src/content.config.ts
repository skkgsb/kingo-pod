import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { GUIDES } from "./lib/guides.mjs";

// The guides, read in docs/, their one place.
const guides = defineCollection({ loader: glob({ pattern: GUIDES, base: "../docs" }) });

export const collections = { guides };
