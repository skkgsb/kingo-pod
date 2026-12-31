import { getCollection } from "astro:content";
import { HOME, INTRO, SANDBOX, inOrder, textFile } from "../lib/knowledge.mjs";

// The list of the guides for an AI, in the form of https://llmstxt.org.
export async function GET() {
  const guides = inOrder(await getCollection("guides"));
  return textFile(`${INTRO}

## Guides

${guides.map((g) => `- [${g.title}](${HOME}${g.id}.md): ${g.about}`).join("\n")}

## Optional

- [All guides in one file](${HOME}llms-full.txt)
- [What the sandbox keeps apart](${SANDBOX}): what the agent can and cannot reach, with every known gap`);
}
