// The guides are the files docs/*-GUIDE.md, read where they live. Each is a
// page named after its file: docs/STUDENT-GUIDE.md is /student-guide/.
export const GUIDES = "*-GUIDE.md";

const BASE = "/kingo-pod/";
const REPO = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";

const escape = (s) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");

// What the website changes in a guide, which stays plain markdown for
// GitHub: the "Jump to:" lines give way to the page's own list; a shell
// line becomes a box with a Copy button, as on the landing page; and a link
// to another file of docs/ goes to its page here, or else to GitHub. A
// visitor of Astro's markdown processor, Sätteri.
export const guidesPlugin = {
  name: "kingo-pod-guides",
  blockquote(node, ctx) {
    if (ctx.textContent(node).startsWith("Jump to:")) ctx.removeNode(node);
  },
  code(node, ctx) {
    if (node.lang === "sh" || node.lang === "powershell") {
      ctx.replaceNode(node, {
        type: "html",
        value: `<div class="cmd"><code>${escape(node.value)}</code><button type="button">Copy</button></div>`,
      });
    }
  },
  link(node, ctx) {
    const m = node.url.match(/^([\w.-]+)\.md(#.*)?$/);
    if (m) ctx.setField(node, "url", m[1].endsWith("-GUIDE") ? `${BASE}${m[1].toLowerCase()}/${m[2] ?? ""}` : REPO + node.url);
  },
};
