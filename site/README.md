# site/ — the website

The website of kingo-pod, at <https://skkgsb.github.io/kingo-pod/>: the
landing page (`src/pages/index.astro`) and each guide `docs/*-GUIDE.md`,
as a page per chapter (`src/pages/[guide]/[...chapter].astro`). A chapter
is a `##` heading. `docs/STUDENT-GUIDE.md` is `/student-guide/`, with the
title, the text before the first chapter and the first chapter, and
`/student-guide/<the chapter's heading>/` for each other chapter. So a new
heading for a chapter gives its page a new address, and the old address is
gone; an address of the old single page with `#` goes to the right page.
`.github/workflows/pages.yml` builds it on every push that changes a guide
or `site/`, and publishes it from `main`.

The guides live in `../docs`, nowhere else, and Astro reads them there.
`src/lib/guides.mjs` changes them on the way: the `# Title` line becomes the
page's title, the `Jump to:` line gives way to the chapters on the left, a shell
block gets a Copy button, and a link to another file of the repo goes to its
page here or to GitHub. So a change to a guide is made in `docs/` and shows
on the website with the next push.

**Mac or Windows.** The switch at the top shows only the parts for the
reader's laptop. In a guide, a part is for one laptop in two cases:

- Its heading says "on a Mac" or "on Windows": the whole section, up to the
  next heading of the same rank or higher. Use a `###` heading for this: the
  list on the left shows every `##` heading, also one for the other laptop.
- A paragraph, a list item or a table row starts with `**On a Mac,**`,
  `**On Windows,**` or `**Under Ubuntu:**` (in a row: its first cell): that
  paragraph, row, or item with all it holds, and nothing after it. A
  passage with more than one paragraph, a command or a list gets a heading.

A reader sees nothing of the other laptop: a sentence for one laptop goes
into a part of its own, never into a sentence for both. In the Windows
part, "terminal" means the Ubuntu window, so a shared sentence says
"terminal" for both.

Words that name both laptops are for both, and so is everything else. A
page without such parts gets no switch. A link to a part for the other
laptop shows that laptop, for the visit.

**Chapters.** A chapter is a `##` heading of the guide itself; one in a
quote or a list is none. The build stops at a chapter for one laptop (give
it a `###` heading) and at a link with `#` to no heading of the guide.

The fonts (Atkinson Hyperlegible Next and Mono) are fetched at build time
and served with the site, so a student's browser asks no one else for them.
The colors are SKKU's: navy `#10427a` for lines, links and buttons, green
`#60bb32` only in shapes.

```sh
npm install && npm run dev
```

opens it at <http://localhost:4321/kingo-pod/>. `npm run dev` and
`npm run build` run Astro with `--force`: Astro keeps the guides it
rendered and would not see a change in `src/lib/guides.mjs`.
