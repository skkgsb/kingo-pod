# site/ — the website

The website of kingo-pod, at <https://skkgsb.github.io/kingo-pod/>: the
landing page (`src/pages/index.astro`) and each guide `docs/*-GUIDE.md`,
as a page per chapter (`src/pages/[guide]/[...chapter].astro`). A chapter
is a `##` heading. `docs/STUDENT-GUIDE.md` is `/student-guide/`, with the
title, the text before the first chapter and the first chapter, and
`/student-guide/<the chapter's heading>/` for each other chapter. So a new
heading for a chapter gives its page a new address, and the old address is
gone; an address of the old single page with `#` goes to the right page.
The quickstarts `docs/*-QUICKSTART.md` are guides too, of one page each, as
they have no `##` heading: `docs/STUDENT-QUICKSTART.md` is
`/student-quickstart/`. A link to a part of another guide, as
`STUDENT-GUIDE.md#before-you-start`, goes to the page of that part, and the
build stops at one that names no heading there (`linkGuides`).
`.github/workflows/pages.yml` builds it on every push that changes a guide,
a quickstart or `site/`, and publishes it from `main`.

The guides live in `../docs`, nowhere else, and Astro reads them there.
`src/lib/guides.mjs` changes them on the way: the `# Title` line becomes the
page's title, the `Jump to:` line gives way to the chapters on the left, a shell
block gets a Copy button, a word of a command with a hyphen (`--yolo`,
`~/ai-mba-2027`, up to 24 characters) stays on one line, in a box and in
the text, and a link to another file of the repo
goes to its page here or to GitHub. So a change to a guide is made in `docs/` and shows
on the website with the next push.

**Mac or Windows.** The switch at the top shows only the parts for the
reader's laptop. In a guide, a part is for one laptop in two cases:

- Its heading says "on a Mac" or "on Windows": the whole section, up to the
  next heading of the same rank or higher. Use a `###` heading for this: the
  list on the left shows every `##` heading, also one for the other laptop.
- A paragraph, a list item or a table row starts with bold words that
  begin "On a Mac", "On Windows" or "Under Ubuntu" (in a row: its first
  cell): that paragraph, row, or item with all it holds, and nothing after
  it. A passage with more than one paragraph, a command or a list gets a
  heading.

Everything else is for both laptops and names neither: a sentence for one
laptop goes into a part of its own. In a guide with parts for one laptop,
the build stops at text for both that names one (Mac, Windows, Ubuntu,
Finder …; `ONE_LAPTOP` in `src/lib/guides.mjs`). Text for both says
"terminal"; a chapter that starts by opening one says which, in a part for
each laptop, since a reader may come to that page first.

A page without parts for one laptop gets no switch. A link to a part for
the other laptop shows that laptop, for the visit.

**Chapters.** A chapter is a `##` heading of the guide itself; one in a
quote or a list is none. The build stops at a chapter for one laptop (give
it a `###` heading) and at a link with `#` to no heading of the guide.

**Steps.** A `###` heading with its number, as `### 1. Install kingo-pod`,
opens a step: on the website, a card with the number in a hexagon, as on
the landing page, up to the next `##` or `###` heading (`after` in
`src/lib/guides.mjs`). The quickstarts are made of them; of the guides, only
`docs/TEAM-SEARCH-GUIDE.md` has some, in its chapter on the address. A part for
one laptop inside a step gets a `####` heading.

**Figures.** `scripts/figures.py` draws the figures of the guides and
writes them to `../docs/img`: `<name>.svg`, 860 wide, and
`<name>-narrow.svg`, 360 wide, for a phone. Change a figure there and run
`python3 -I scripts/figures.py`; `npm run build` checks that the files
match it. A guide shows one with a paragraph of its own,
`![what it shows](img/<name>.svg)`. GitHub shows that file, in the
colors of the reader's system. The website puts both files into the page,
in the page's colors, and shows the narrow one when the column is narrower
than 680 pixels. The words in a figure and its alt text count as text of
the guide for the rules on laptops above.

**Ask an AI.** Every page ends with buttons for the reader's own AI
(`src/components/AskAI.astro`). ChatGPT and Claude open with a first message
that names `/llms.txt`; for any other AI, "Copy all guides" copies them. (A
button for Gemini, which takes no message from a link, went on 31 Dec 2026.)
The build makes the text for them from `../docs`
(`src/lib/knowledge.mjs`): `/llms.txt` is the list of the guides, in the form
of <https://llmstxt.org>, `/student-guide.md` and the others are one guide
each, and `/llms-full.txt` is all of them, for the button "Copy all guides". A
new guide needs a line there that says what it is for; without it, the build
stops. The two chats' addresses are not documented by their makers: try the
buttons now and then.

The fonts (Atkinson Hyperlegible Next and Mono) are fetched at build time
and served with the site, so a student's browser asks no one else for them.
The colors are SKKU's: navy `#10427a` for lines, links and buttons, green
`#60bb32` only in shapes.

```sh
npm install && npm run dev
```

opens it at <http://localhost:4321/kingo-pod/>. `npm run dev` and
`npm run build` run Astro with `--force`: Astro keeps the guides it
rendered and would not see a change in `src/lib/guides.mjs` or in
`../docs/img`.
