import { getCollection } from "astro:content";
import { INTRO, SANDBOX, inOrder, textFile } from "../lib/knowledge.mjs";

// Every guide in one text, for the Copy button of "Ask an AI".
export async function GET() {
  const guides = inOrder(await getCollection("guides"));
  return textFile([`${INTRO}\n- What the agent can and cannot reach, in detail: ${SANDBOX}`, ...guides.map((g) => g.text)].join("\n\n---\n\n"));
}
