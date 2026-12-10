// The guides are the files docs/*-GUIDE.md, read where they live. Each is a
// page named after its file: docs/STUDENT-GUIDE.md is /student-guide/.
export const GUIDES = "*-GUIDE.md";

const BASE = "/kingo-pod/";
const REPO = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";

const el = (tagName, properties, ...children) => ({ type: "element", tagName, properties, children });
const text = (value) => ({ type: "text", value });

// Which laptop a part of a guide is for, by its words: a heading that says
// "on a Mac" or "on Windows", or a paragraph or list item that starts with
// such words in bold ("**On Windows,**", "**Under Ubuntu:**").
const laptopOf = (words) => (/\bon a mac\b/i.test(words) ? "mac" : /\b(on windows|under ubuntu)\b/i.test(words) ? "win" : undefined);

// What the website changes in a guide, which stays plain markdown for
// GitHub: the "Jump to:" lines give way to the page's own list; a shell
// line becomes a box with a Copy button, as on the landing page; a link to
// another file of docs/ goes to its page here, or else to GitHub; and a
// part for one laptop is marked, so that the switch at the top shows only
// the parts for the reader's laptop. A visitor of the HTML that Astro's
// markdown processor, Sätteri, makes of a guide. It tells the page whether
// it marked anything (remarkPluginFrontmatter.laptops).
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
        const code = node.children.find((c) => c.tagName === "code");
        const lang = code?.properties.className?.find((c) => c.startsWith("language-"));
        if (lang === "language-sh" || lang === "language-powershell") {
          ctx.replaceNode(node, el("div", { className: ["cmd"] }, el("code", {}, text(ctx.textContent(code).trimEnd())), el("button", { type: "button" }, text("Copy"))));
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
      filter: ["p", "li"],
      visit(node, ctx) {
        const first = node.children.find((c) => c.type !== "text" || c.value.trim());
        if (first?.tagName === "strong") mark(node, laptopOf(ctx.textContent(first)), ctx);
      },
    },
  ],
  // A heading for one laptop marks its whole section, up to the next heading
  // of the same rank or higher.
  after(root, ctx) {
    let laptop, rank;
    for (const node of root.children) {
      const h = node.type === "element" && /^h([1-6])$/.exec(node.tagName);
      if (h && (!laptop || +h[1] <= rank)) [laptop, rank] = [laptopOf(ctx.textContent(node)), +h[1]];
      if (node.type === "element") mark(node, laptop, ctx);
    }
  },
};

function mark(node, laptop, ctx) {
  if (!laptop) return;
  ctx.setProperty(node, "dataOs", laptop);
  ctx.data.astro.frontmatter.laptops = true;
}
