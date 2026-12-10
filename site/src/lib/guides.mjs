// The guides are the files docs/*-GUIDE.md, read where they live. Each is a
// page named after its file: docs/STUDENT-GUIDE.md is /student-guide/.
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

function mark(node, laptop, ctx) {
  if (!laptop) return;
  ctx.setProperty(node, "dataOs", laptop);
  if (ctx.data.astro) ctx.data.astro.frontmatter.laptops = true;
}
