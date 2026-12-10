# site/ — the website

The website of kingo-pod, at <https://skkgsb.github.io/kingo-pod/>: the
landing page (`src/pages/index.astro`) and a page for each guide
`docs/*-GUIDE.md` (`src/pages/[guide].astro`): `docs/STUDENT-GUIDE.md` is
`/student-guide/`. `.github/workflows/pages.yml` builds it on every push
that changes a guide or `site/`, and publishes it from `main`.

The guides live in `../docs`, nowhere else, and Astro reads them there.
`src/lib/guides.mjs` changes them on the way: the `# Title` line becomes the
page's title, the `Jump to:` line gives way to the list on the left, a shell
block gets a Copy button, and a link to another file of the repo goes to its
page here or to GitHub. So a change to a guide is made in `docs/` and shows
on the website with the next push.

**Mac or Windows.** The switch at the top shows only the parts for the
reader's laptop. In a guide, a part is for one laptop when its heading says
"on a Mac" or "on Windows" (the whole section, up to the next heading of the
same rank or higher), or when a paragraph or a list item starts with such
words in bold: `**On a Mac,**`, `**On Windows,**`, `**Under Ubuntu:**`.
Everything else shows for both, and a guide without such parts gets no
switch. A link to a part for the other laptop shows that laptop.

The fonts (Atkinson Hyperlegible Next and Mono) are fetched at build time
and served with the site, so a student's browser asks no one else for them.
The colors are SKKU's: navy `#10427a` for lines, links and buttons, green
`#60bb32` only in shapes.

```sh
npm install && npm run dev
```

opens it at <http://localhost:4321/kingo-pod/>.
