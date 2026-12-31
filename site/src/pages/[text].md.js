import { getCollection } from "astro:content";
import { inOrder, textFile } from "../lib/knowledge.mjs";

// Each guide as text: /student-guide.md beside the pages of /student-guide/.
export async function getStaticPaths() {
  return inOrder(await getCollection("guides")).map(({ id, text }) => ({ params: { text: id }, props: { text } }));
}

export const GET = ({ props }) => textFile(props.text);
