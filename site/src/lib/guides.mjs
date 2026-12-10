// The guides are the files docs/*-GUIDE.md, read where they live. Each is
// named after its file: docs/STUDENT-GUIDE.md is /student-guide/.
export const GUIDES = "*-GUIDE.md";

const BASE = "/kingo-pod/";
const REPO = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";

const el = (tagName, properties, ...children) => ({ type: "element", tagName, properties, children });
const text = (value) => ({ type: "text", value });
const first = (node) => node.children.find((c) => c.type !== "text" || c.value.trim());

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
// another file of docs/ goes to its page here, or else to GitHub; and a
// part for one laptop is marked, so that the switch at the top shows only
// the parts for the reader's laptop (site/README.md has the rules). A
// visitor of the HTML that Astro's markdown processor, Sätteri, makes of a
// guide. It tells the page whether it marked anything
// (remarkPluginFrontmatter.laptops).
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
        if (m) ctx.setProperty(node, "href", m[1].endsWith("-GUIDE") ? `${BASE}${m[1].toLowerCase()}/${m[2] ?? ""}` : REPO + m[0]);
      },
    },
    {
      // A paragraph or list item that starts with "On a Mac", "On Windows"
      // or "Under Ubuntu" in bold. In a list with blank lines between its
      // items, the bold words open the item's first paragraph.
      filter: ["p", "li"],
      visit(node, ctx) {
        let lead = first(node);
        if (lead?.tagName === "p") lead = first(lead);
        const words = lead?.tagName === "strong" ? ctx.textContent(lead) : "";
        if (/^(on a mac|on windows|under ubuntu)\b/i.test(words)) mark(node, laptopOf(words), ctx);
      },
    },
  ],
  // A heading for one laptop marks its whole section, up to the next heading
  // of the same rank or higher.
  after(root, ctx) {
    let laptop, rank;
    for (const node of root.children) {
      if (node.type !== "element") continue;
      const r = Number(/^h([1-6])$/.exec(node.tagName)?.[1]);
      if (r && (!laptop || r <= rank)) {
        laptop = laptopOf(ctx.textContent(node));
        rank = r;
      }
      mark(node, laptop, ctx);
    }
  },
};

// A guide on the website is a page per chapter, a "##" heading. The first
// page, at the guide's own address, has the title, the text before the
// first chapter and the first chapter; each other chapter is a page named
// after its heading. A link to a part on another page goes there. Takes
// the guide's HTML and headings, as Astro rendered them, and the guide's
// address; gives each page its address, its title (the chapter's), its
// HTML, the ids it holds and its "###" headings (with the laptop they are
// for, if one).
export function chapters(html, headings, base) {
  const parts = html.split(/(?=<h2[\s>])/);
  if (parts.length > 1) parts.splice(0, 2, parts[0] + parts[1]);
  const titles = headings.filter((h) => h.depth === 2).map((h) => h.text);
  const where = {};
  const laptop = {};
  const pages = parts.map((part, i) => {
    const page = { slug: "", url: base, title: titles[i], html: part, ids: [] };
    for (const [, rank, attrs] of part.matchAll(/<h([1-6])\b([^>]*)>/g)) {
      const id = attrs.match(/\bid="([^"]+)"/)?.[1];
      if (!id) continue;
      if (i && rank === "2" && !page.slug) {
        page.slug = id;
        page.url = `${base}${id}/`;
      }
      laptop[id] = attrs.match(/\bdata-os="([^"]+)"/)?.[1];
      where[id] = page;
      page.ids.push(id);
    }
    return page;
  });
  for (const page of pages) {
    page.html = page.html.replace(/href="#([^"]+)"/g, (link, id) => {
      const to = where[id];
      return to && to !== page ? `href="${to.url}${id === to.slug ? "" : `#${id}`}"` : link;
    });
    page.parts = headings.filter((h) => h.depth === 3 && where[h.slug] === page).map((h) => ({ ...h, laptop: laptop[h.slug] }));
  }
  return pages;
}

function mark(node, laptop, ctx) {
  if (!laptop) return;
  ctx.setProperty(node, "dataOs", laptop);
  if (ctx.data.astro) ctx.data.astro.frontmatter.laptops = true;
}
