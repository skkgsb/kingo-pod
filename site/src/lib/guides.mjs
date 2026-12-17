import { readFileSync } from "node:fs";

// The guides are the files docs/*-GUIDE.md and the quickstarts
// docs/*-QUICKSTART.md, read where they live. Each is named after its file:
// docs/STUDENT-GUIDE.md is /student-guide/, docs/STUDENT-QUICKSTART.md is
// /student-quickstart/.
const KINDS = ["GUIDE", "QUICKSTART"];
export const GUIDES = KINDS.map((kind) => `*-${kind}.md`);
const GUIDE = new RegExp(`-(${KINDS.join("|")})$`);

// The figures of the guides, made by site/scripts/figures.py.
const IMG = new URL("../../../docs/img/", import.meta.url);

const BASE = "/kingo-pod/";
const REPO = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";
const CHAPTER = "<!--kingo-pod chapter-->";

// The address of a guide, by its file's name: STUDENT-GUIDE is /kingo-pod/student-guide/.
export const guideUrl = (name) => `${BASE}${name.toLowerCase()}/`;

const el = (tagName, properties, ...children) => ({ type: "element", tagName, properties, children });
const text = (value) => ({ type: "text", value });
const raw = (value) => ({ type: "raw", value });
const solid = (c) => c.type !== "text" || c.value.trim(); // not only blanks
const first = (node) => node.children.find(solid);
// A command breaks at its spaces, not within a word such as --yolo or
// ~/ai-mba-2027, where a browser breaks after a hyphen: such a word of up to
// 24 characters stays on one line (.nw, src/styles/site.css). A longer one,
// such as an address, still breaks, and so does a name such as
// kingo-pod-course.toml in the narrow column of a table: there only an
// option (.opt: --continue) stays whole (src/styles/guide.css). The rest stays one text, so that walk()
// sees two-word names such as "Quick Actions" whole.
const nowrap = (word) => word.includes("-") && word.length <= 24;
const keepWords = (line) =>
  line.split(/( +)/).reduce((kids, w) => {
    const last = kids.at(-1);
    if (!w) return kids;
    if (nowrap(w)) kids.push(el("span", { className: w.startsWith("-") ? ["nw", "opt"] : ["nw"] }, text(w)));
    else if (last?.type === "text") last.value += w;
    else kids.push(text(w));
    return kids;
  }, []);
const inPre = new WeakSet(); // the code of a block, which the visitor of "code" leaves alone

// Which laptop words name: "on a Mac", or "on Windows" or "under Ubuntu".
// Words that name both, or neither, are for both.
function laptopOf(words) {
  const mac = /\bon a mac\b/i.test(words);
  const win = /\b(on windows|under ubuntu)\b/i.test(words);
  if (mac !== win) return mac ? "mac" : "win";
}

// What the website changes in a guide, which stays plain markdown for
// GitHub: the "Jump to:" lines give way to the page's own list; a shell
// line becomes a box with a Copy button, as on the landing page, and may
// break after a /, so that a long line does not break within a word; a link to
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
        if (code) inPre.add(code);
        if (code?.data?.lang === "sh" || code?.data?.lang === "powershell") {
          const line = ctx.textContent(code).trimEnd().split(/(?<=\/)(?!\/)/);
          const parts = line.flatMap((part, i) => (i ? [el("wbr", {}), ...keepWords(part)] : keepWords(part)));
          ctx.replaceNode(node, el("div", { className: ["cmd"] }, el("code", {}, ...parts), el("button", { type: "button" }, text("Copy"))));
        }
      },
    },
    {
      // Inline code keeps its words with a hyphen together (keepWords).
      filter: ["code"],
      visit(node, ctx) {
        const line = ctx.textContent(node);
        if (inPre.has(node) || line.includes("\n") || !line.split(" ").some(nowrap)) return;
        ctx.replaceNode(node, el("code", node.properties, ...keepWords(line)));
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
  // of the guide itself, not one in a quote or a list. A step is a "###"
  // heading with its number, as "### 1. Install kingo-pod" in a quickstart:
  // it becomes a card, up to the next "##" or "###" heading, with the
  // number in a hexagon, as the steps of the landing page have it (.card
  // and .sh in src/styles/site.css).
  after(root, ctx) {
    let laptop, rank, step;
    const seen = { parts: false, words: [] };
    for (const node of root.children) {
      if (node.type !== "element") continue;
      const r = Number(/^h([1-6])$/.exec(node.tagName)?.[1]);
      if (step && r && r <= 3) {
        ctx.insertBefore(node, raw("</section>"));
        step = false;
      }
      if (node.tagName === "h2") ctx.insertBefore(node, raw(CHAPTER));
      const words = r === 3 && first(node);
      const no = words?.type === "text" && /^(\d+)\.\s+/.exec(words.value);
      if (no) {
        ctx.insertBefore(node, raw('<section class="card">'));
        ctx.setProperty(node, "className", ["sh"]);
        ctx.insertBefore(words, raw(`<svg viewBox="-20 -20 40 40" aria-hidden="true"><use href="#hx"/><text y="7">${no[1]}</text></svg>`));
        ctx.insertBefore(words, el("span", { className: ["no"] }, text(no[0]))); // for the list of parts, the heading's id and a screen reader
        ctx.replaceNode(words, text(words.value.slice(no[0].length)));
        step = true;
      }
      if (r && (!laptop || r <= rank)) {
        laptop = laptopOf(ctx.textContent(node));
        rank = r;
      }
      if (laptop) {
        ctx.setProperty(node, "dataOs", laptop);
        seen.parts = true;
      } else walk(node, ctx, seen);
    }
    if (step) ctx.appendChild(root, raw("</section>"));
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
  const svg = (file) => raw(readFileSync(new URL(file, IMG), "utf8"));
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

// A link to a part of another guide, as STUDENT-GUIDE.md#before-you-start
// from a quickstart, goes to the page of that part, as a link within a
// guide does, and a link to no heading of that guide stops the build. Takes
// every guide with its name and its pages, as chapters() made them.
export function linkGuides(guides) {
  for (const guide of guides) {
    for (const page of guide.pages) {
      page.html = page.html.replace(/(<a\b[^>]*?\bhref=")([^"#]+)#([^"]+)"/g, (link, start, url, id) => {
        const other = guides.find((g) => g.pages[0].url === url);
        if (!other) return link;
        const to = other.pages.find((p) => p.ids.includes(id));
        if (!to) throw new Error(`${guide.name}: a link to ${url}#${id}, which is no heading there`);
        return `${start}${to.url}${id === to.slug ? "" : `#${id}`}"`;
      });
    }
  }
}
