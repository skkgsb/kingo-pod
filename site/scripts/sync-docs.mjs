/**
 * The guides live in ../docs and stay plain markdown for GitHub. This script
 * copies each into the Astro content folder (gitignored) and changes what
 * differs on the website: the "# Title" line becomes the page's title, the
 * "Jump to:" line gives way to the page's own list, and a link to another
 * file of the repo goes to that file on GitHub. Runs before every dev and
 * build (package.json).
 */
import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const DOCS = fileURLToPath(new URL("../../docs", import.meta.url));
const OUT = fileURLToPath(new URL("../src/content/guides", import.meta.url));
const REPO = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";

/** A guide's file and its page; keep in step with src/pages. */
const PAGES = { "STUDENT-GUIDE.md": "guide" };

const rewrite = (md, file) => {
  const title = md.match(/^# (.*)\n/)?.[1];
  if (!title) throw new Error(`${file}: the first line is not "# Title"`);
  const body = md
    .replace(/^# .*\n\n/, "")
    .replace(/^> \*\*Jump to:\*\*(?:.*\n)*?\n/m, "")
    .replace(/\]\(([\w.-]+\.md)(#[^)]*)?\)/g, (_, f, hash = "") => `](${REPO}${f}${hash})`);
  return `---\ntitle: ${JSON.stringify(title)}\n---\n\n${body}`;
};

await rm(OUT, { recursive: true, force: true });
await mkdir(OUT, { recursive: true });
for (const [file, page] of Object.entries(PAGES)) {
  await writeFile(join(OUT, `${page}.md`), rewrite(await readFile(join(DOCS, file), "utf8"), file));
}
console.log(`[sync] ${Object.keys(PAGES).length} guide(s) from docs/`);
