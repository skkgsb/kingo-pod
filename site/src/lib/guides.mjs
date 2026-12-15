import { readFileSync } from "node:fs";

// The guides are the files docs/*-GUIDE.md and the quickstarts
// docs/*-QUICKSTART.md, read where they live. Each is named after its file:
// docs/STUDENT-GUIDE.md is /student-guide/, docs/STUDENT-QUICKSTART.md is
// /student-quickstart/.
export const GUIDES = ["*-GUIDE.md", "*-QUICKSTART.md"];
const GUIDE = /-(GUIDE|QUICKSTART)$/;

// The figures of the guides, made by site/scripts/figures.py.
const IMG = new URL("../../../docs/img/", import.meta.url);

const BASE = "/kingo-pod/";
const REPO = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";
const CHAPTER = "<!--kingo-pod chapter-->";

// The address of a guide, by its file's name: STUDENT-GUIDE is /kingo-pod/student-guide/.
export const guideUrl = (name) => `${BASE}${name.toLowerCase()}/`;

const el = (tagName, properties, ...children) => ({ type: "element", tagName, properties, children });
const text = (value) => ({ type: "text", value });
const solid = (c) => c.type !== "text" || c.value.trim(); // not only blanks
const first = (node) => node.children.find(solid);

// Which laptop words name: "on a Mac", or "on Windows" or "under Ubuntu".
// Words that name both, or neither, are for both.
function laptopOf(words) {
  const mac = /\bon a mac\b/i.test(words);
  const win = /\b(on windows|under ubuntu)\b/i.test(words);
  if (mac !== win) return mac ? "mac" : "win";
}

// What the website changes in a guide, which stays plain markdown for
// GitHub: the "Jump to:" lines give way to the page's own list; a shell
// line becomes a box with a Copy button, as on the landing page; a link to
// another file of docs/ goes to its page here, or else to GitHub; a figure
// of docs/img goes into the page; and a part for one laptop is marked, so that the switch at the top shows only
// the parts for the reader's laptop (site/README.md has the rules). A
// visitor of the HTML that Astro's markdown processor, Sätteri, makes of a
// guide. It also marks where each chapter begins, for chapters() below.
export const guidesPlugin = {
  name: "kingo-pod-guides",
  element: [
    {
      filter: ["blockquote"],
      visit(node, ctx) {
        if (ctx.textContent(node).trimStart().startsWith("Jump to:")) ctx.removeNode(node);
      },
    },
    {
      filter: ["pre"],
      visit(node, ctx) {
        const code = first(node);
        if (code?.data?.lang === "sh" || code?.data?.lang === "powershell") {
          ctx.replaceNode(
            node,
            el("div", { className: ["cmd"] }, el("code", {}, text(ctx.textContent(code).trimEnd())), el("button", { type: "button" }, text("Copy"))),
          );
        }
      },
    },
    {
      filter: ["a"],
      visit(node, ctx) {
        const m = String(node.properties.href ?? "").match(/^([\w.-]+)\.md(#.*)?$/);
        if (m) ctx.setProperty(node, "href", GUIDE.test(m[1]) ? guideUrl(m[1]) + (m[2] ?? "") : REPO + m[0]);
      },
    },
    {
      filter: ["p"],
      visit(node, ctx) {
        const kids = node.children.filter(solid);
        const img = kids.length === 1 && kids[0].tagName === "img" ? kids[0].properties : {};
        const m = String(img.src ?? "").match(/^img\/([\w-]+)\.svg$/);
        if (m) ctx.replaceNode(node, figure(m[1], String(img.alt ?? "").replace(/\s+/g, " ")));
      },
    },
  ],
  // A heading for one laptop marks its whole section, up to the next heading
  // of the same rank or higher; in the text for both, walk() marks the
  // paragraphs, items and rows for one laptop. A chapter is a "##" heading
  // of the guide itself, not one in a quote or a list.
  after(root, ctx) {
    let laptop, rank;
    const seen = { parts: false, words: [] };
    for (const node of root.children) {
      if (node.type !== "element") continue;
      if (node.tagName === "h2") ctx.insertBefore(node, { type: "raw", value: CHAPTER });
      const r = Number(/^h([1-6])$/.exec(node.tagName)?.[1]);
      if (r && (!laptop || r <= rank)) {
        laptop = laptopOf(ctx.textContent(node));
        rank = r;
      }
      if (laptop) {
        ctx.setProperty(node, "dataOs", laptop);
        seen.parts = true;
      } else walk(node, ctx, seen);
    }
    if (seen.parts && seen.words.length) {
      throw new Error(`text for both laptops names one: "${seen.words[0]}"; give it a part of its own (site/README.md, "Mac or Windows")`);
    }
  },
};

// A figure: a paragraph that is only ![what it shows](img/<name>.svg).
// GitHub shows that file. Here the page holds the figure itself, so that
// the page's colors and its light/dark switch reach it, together with
// <name>-narrow.svg for a phone (src/styles/guide.css shows one of the
// two); the alt text says what it shows. walk() checks its words as any
// other text.
function figure(name, alt) {
  const svg = (file) => ({ type: "raw", value: readFileSync(new URL(file, IMG), "utf8") });
  return el(
    "figure",
    { className: ["figure"], role: "img", ariaLabel: alt },
    el("div", { className: ["wide"] }, svg(`${name}.svg`)),
    el("div", { className: ["narrow"] }, svg(`${name}-narrow.svg`)),
  );
}

// Words that name one laptop, which text for both must not have.
// (A name of two words may wrap across lines.)
const ONE_LAPTOP =
  /\b(Mac(Book|s)?|macOS|Finder|FileVault|Touch\s+ID|Quick\s+Actions|Windows|Ubuntu|Linux|WSL|PowerShell|File\s+Explorer|explorer\.exe|Start\s+menu|BitLocker)\b|⌘|\/mnt\/c\b/;

// Walks text for both laptops: marks a paragraph, list item or table row
// that starts with "On a Mac", "On Windows" or "Under Ubuntu" in bold (in a
// list with blank lines between its items, the bold words open the item's
// first paragraph; in a row, its first cell), and collects the rest's words
// for one laptop: in its text, a figure's alt text and the text in a
// figure's drawing.
function walk(node, ctx, seen) {
  const words =
    node.type === "text" ? [node.value]
    : node.type === "raw" ? node.value.replace(/<style>[\s\S]*?<\/style>/g, "").split(/<[^>]*>/)
    : [String(node.properties?.ariaLabel ?? "")];
  for (const w of words) if (ONE_LAPTOP.test(w)) seen.words.push(w.replace(/\s+/g, " ").trim());
  if (node.type !== "element") return;
  if (["p", "li", "tr"].includes(node.tagName)) {
    let lead = first(node);
    if (lead?.tagName === "p" || lead?.tagName === "td") lead = first(lead);
    const words = lead?.tagName === "strong" ? ctx.textContent(lead) : "";
    const laptop = /^(on a mac|on windows|under ubuntu)\b/i.test(words) && laptopOf(words);
    if (laptop) {
      ctx.setProperty(node, "dataOs", laptop);
      seen.parts = true;
      return;
    }
  }
  for (const child of node.children) walk(child, ctx, seen);
}

// A guide on the website is a page per chapter. The first page, at the
// guide's own address, has the title, the text before the first chapter and
// the first chapter; each other chapter is a page named after its heading.
// Takes the guide's HTML and headings, as Astro rendered them, and its
// file's name; gives each page its address, its title (the chapter's), its
// HTML, the ids of its headings and its "###" headings (with the laptop
// they are for, if one). A link to a part on another page goes there. A
// chapter for one laptop, and a link to no heading, stop the build.
export function chapters(html, headings, name) {
  const base = guideUrl(name);
  const parts = html.split(CHAPTER);
  if (parts.length > 1) parts.splice(0, 2, parts[0] + parts[1]);
  const pages = parts.map((part, i) => {
    const page = { url: base, html: part, ids: [], parts: [] };
    for (const [, rank, attrs] of part.matchAll(/<h([1-6])\b([^>]*)>/g)) {
      const id = attrs.match(/\bid="([^"]+)"/)?.[1];
      if (!id) continue;
      const text = headings.find((h) => h.slug === id)?.text;
      const laptop = attrs.match(/\bdata-os="([^"]+)"/)?.[1];
      if (rank === "2" && !page.title) {
        if (laptop) throw new Error(`${name}: the chapter "${text}" is for one laptop; give it a ### heading (site/README.md)`);
        page.title = text;
        if (i) {
          page.slug = id;
          page.url = `${base}${id}/`;
        }
      }
      if (rank === "3") page.parts.push({ slug: id, text, laptop });
      page.ids.push(id);
    }
    return page;
  });
  for (const page of pages) {
    page.html = page.html.replace(/(<a\b[^>]*?\bhref=")#([^"]+)"/g, (link, start, id) => {
      const to = pages.find((p) => p.ids.includes(id));
      if (!to) throw new Error(`${name}: a link to #${id}, which is no heading of the guide`);
      if (to === page) return link;
      return `${start}${to.url}${id === to.slug ? "" : `#${id}`}"`;
    });
  }
  return pages;
}
