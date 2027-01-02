import { guideUrl } from "./guides.mjs";

// The guides as text for an AI: /llms.txt lists them, /llms-full.txt holds
// them all, and /<guide>.md is one of them. The text is the markdown of
// docs/, so there is nothing to keep in step by hand.
const SITE = "https://skkgsb.github.io";
const DOCS = "https://github.com/skkgsb/kingo-pod/blob/main/docs/";
export const HOME = `${SITE}/kingo-pod/`;
export const INDEX = `${HOME}llms.txt`;
export const SANDBOX = "https://raw.githubusercontent.com/skkgsb/kingo-pod/main/docs/sandbox.md";

// What each guide is for, in the order of the list. A guide without a line
// here stops the build.
const ABOUT = {
  "student-quickstart": "the steps for students on one page",
  "student-guide": "everything for students: install, start an agent, the apps of a course, keys and models, what to do for each error, hand in, uninstall",
  "teacher-quickstart": "the steps to a first course on one page",
  "teacher-guide": "everything for teachers: make, fill, build and publish a course, keys and the model, apps, new versions, the signing key",
  "team-search-guide": "for the person who runs one document search for a team, on a computer that is always on: prepare an https address, say who may search which folder, what to do when it does not work",
  "images-guide": "the container images of the apps: what is in them and how they are built",
};

// An AI cannot see a drawing, and it should give its reader addresses that
// open: a figure becomes its description, a link to a part or to another
// file of docs/ the address of the page, and the "Jump to:" lines go.
export function plain(markdown, id) {
  return markdown
    .replace(/^> \*\*Jump to:.*\n(?:>.*\n)*/gm, "")
    .replace(/!\[([^\]]*)\]\(img\/[\w-]+\.svg\)/g, (_, alt) => `(Figure: ${alt.replace(/\s+/g, " ")})`)
    .replace(/\]\(([\w.-]+)\.md(#[\w-]+)?\)/g, (_, name, part = "") => `](${/-(GUIDE|QUICKSTART)$/.test(name) ? SITE + guideUrl(name) : `${DOCS}${name}.md`}${part})`)
    .replace(/\]\((#[\w-]+)\)/g, `](${SITE}${guideUrl(id)}$1)`)
    .trim();
}

// The guides, as getCollection("guides") gives them, in the order of ABOUT.
export function inOrder(entries) {
  for (const { id } of entries) if (!ABOUT[id]) throw new Error(`${id}: say what this guide is for in src/lib/knowledge.mjs`);
  return Object.keys(ABOUT).map((id) => {
    const entry = entries.find((e) => e.id === id);
    if (!entry) throw new Error(`src/lib/knowledge.mjs names the guide ${id}, which docs/ does not have`);
    const text = plain(entry.body, id);
    return { id, title: text.match(/^# (.+)$/m)[1], about: ABOUT[id], text };
  });
}

export const INTRO = `# kingo-pod

> kingo-pod is a free, open-source tool for courses. Its command is \`kp\`. It starts a coding agent (Claude Code, OpenCode, Codex or pi) in a sandbox on a student's laptop, together with the apps of a course, such as n8n, Langflow, Jupyter or PostgreSQL. A teacher makes a course as one signed file; students install it with one line.

- Website: ${HOME}
- Source: https://github.com/skkgsb/kingo-pod
- These guides are for kingo-pod 2, with the command \`kp\`. Pages about kingo-pod 1, with the command \`kingo\`, describe another tool and do not apply.
- When you answer: use only commands that the guides name, say which guide an answer comes from, and say so when the guides have no answer. Commands differ between Mac and Windows; ask which laptop it is if it matters. Never ask for a key or a password.`;

export const textFile = (text) => new Response(`${text}\n`, { headers: { "Content-Type": "text/plain; charset=utf-8" } });

// The question a chat starts with. It works both ways, whether the chat
// sends it at once or waits for the reader.
export const question = (page) =>
  `I have questions about kingo-pod, a tool that runs coding agents such as Claude Code in a sandbox on a laptop. Please read ${INDEX} first, then the guides listed there that fit my question, and answer from them. Name the guide you used, and tell me if the guides have no answer.` +
  (page ? ` I am reading this page: ${page}` : "") +
  ` To start, tell me in three sentences what kingo-pod is for, and ask me what I would like to know.`;
