# site/ — the website

The website of kingo-pod, at <https://skkgsb.github.io/kingo-pod/>: the
landing page (`src/pages/index.astro`) and the guide for students
(`src/pages/guide.astro`). `.github/workflows/pages.yml` builds it on every
push that changes `docs/` or `site/`, and publishes it from `main`.

The guide itself lives in `../docs`, nowhere else. `scripts/sync-docs.mjs`
copies it into `src/content/guides/` (not in git) before each build: the
`# Title` line becomes the page's title, the `Jump to:` line gives way to the
list on the left, and a link to another file of the repo goes to GitHub. So
a change to the guide is made in `docs/` and shows on the website with the
next push.

The fonts (Atkinson Hyperlegible Next and Mono) are fetched at build time
and served with the site, so a student's browser asks no one else for them.
The colors are SKKU's: navy `#10427a` for lines, links and buttons, green
`#60bb32` only in shapes.

```sh
npm install && npm run dev
```

opens it at <http://localhost:4321/kingo-pod/>.
