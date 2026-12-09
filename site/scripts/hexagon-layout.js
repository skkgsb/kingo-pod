// Lays out the text that each side of the hexagon shows on hover. The
// lines are fixed in src/pages/index.astro, because the font, the shapes
// and the viewBox never change; this runs only when a text does:
//
// 1. Change the words in a side's <g class="say"> in index.astro. Where the
//    lines break does not matter; the lines of class "b" are the bold lead,
//    which gets lines of its own.
// 2. Build, open the landing page, and paste this file into the browser's
//    console.
// 3. Put the markup it prints in place of each side's <g class="say">. If it
//    names another size than 14px, change .face .say in site.css too.
//
// The text is centred on the title's axis where it fits so; else each line
// starts at the field's edge and the text flows around the ring. One size
// for all three sides: the largest at which every text fits.

const NS = "http://www.w3.org/2000/svg";
const SIZES = [15, 14.5, 14, 13.5, 13, 12.5, 12];
const P = 11; // room to the field's edge, beyond its line

// For one side: at each size, the lines of its text, or nothing where the
// text does not fit.
function plans(face) {
  // the words of the text as the page has them now: the bold lines are the lead
  const old = face.querySelector(".say");
  const lines = (sel) => [...old.querySelectorAll(sel)].map((t) => t.textContent).join(" ");
  const said = [["b", lines("text.b")], ["", lines("text:not(.b)")]];
  old.remove();
  const fld = face.querySelector(".fld");
  const lab = face.querySelector(".lab");
  const [ax, ay] = lab.getAttribute("transform").match(/-?[\d.]+/g).map(Number);
  const lb = lab.getBBox();
  const want = ay + lb.y + lb.height / 2;
  const fb = fld.getBBox();
  const g = document.createElementNS(NS, "g");
  g.setAttribute("class", "say");
  face.appendChild(g);
  const probe = document.createElementNS(NS, "text");
  g.appendChild(probe);

  // the field as a grid (2 units across, 1 down): which points lie in it
  const X0 = fb.x, NX = Math.floor(fb.width / 2) + 1, Y0 = Math.floor(fb.y), NY = Math.ceil(fb.height) + 1;
  const grid = Array.from({ length: NY }, (_, j) =>
    Uint8Array.from({ length: NX }, (_, i) => (fld.isPointInFill(new DOMPoint(X0 + 2 * i, Y0 + j)) ? 1 : 0)),
  );
  // the longest stretch of the band [yt, yb] that lies in the field, with room P to its sides
  const cache = new Map();
  const run = (yt, yb) => {
    const j0 = Math.floor(yt) - Y0, j1 = Math.ceil(yb) - Y0, key = j0 * 1000 + j1;
    if (j0 < 0 || j1 >= NY) return [0, 0];
    if (cache.has(key)) return cache.get(key);
    let best = [0, 0], from = -1;
    for (let i = 0; i <= NX; i++) {
      let ok = i < NX;
      for (let j = j0; ok && j <= j1; j++) ok = grid[j][i] === 1;
      if (ok && from < 0) from = i;
      if (!ok && from >= 0) {
        if (i - 1 - from > best[1] - best[0]) best = [from, i - 1];
        from = -1;
      }
    }
    const xl = X0 + 2 * best[0], xr = X0 + 2 * best[1];
    const r = xr - xl > 2 * P ? [xl + P, xr - P] : [0, 0];
    cache.set(key, r);
    return r;
  };

  const width = (t, c) => {
    probe.setAttribute("class", c);
    probe.textContent = t;
    return probe.getComputedTextLength();
  };
  const out = {};
  for (const fs of SIZES) {
    g.style.fontSize = fs + "px";
    // the bold lead ends its line; "Claude Code" stays on one line
    const words = said.flatMap(([c, t]) =>
      t
        .replaceAll("Claude Code", "Claude Code")
        .split(" ")
        .map((w, i, a) => ({ w, c, len: width(w, c), br: c === "b" && i === a.length - 1 })),
    );
    const sp = width("a a", "") - width("aa", "");
    const asc = fs * 0.76, desc = fs * 0.24, LH = fs * 1.34;
    // no line in a narrow tip of the field: each at least 60 % of the widest, or nine letters' heights
    let widest = 0;
    for (let y = fb.y; y < fb.y + fb.height; y += 3) {
      const [l, r] = run(y - asc, y + desc);
      widest = Math.max(widest, r - l);
    }
    const minw = Math.min(0.6 * widest, 9 * fs);
    const fit = (centred) => {
      const span = ([xl, xr]) => (centred ? [ax - Math.min(ax - xl, xr - ax), ax + Math.min(ax - xl, xr - ax)] : [xl, xr]);
      let best = null;
      for (let y0 = fb.y + asc; y0 < fb.y + fb.height; y0 += 2) {
        const lines = [];
        let k = 0;
        while (k < words.length) {
          // the first line keeps room P above it too
          const y = y0 + lines.length * LH;
          const [xl, xr] = span(run(y - asc - (lines.length ? 0 : P), y + desc));
          if (xr - xl < Math.max(minw, words[k].len)) break;
          const line = [words[k]];
          let len = words[k++].len;
          while (k < words.length && !words[k - 1].br && len + sp + words[k].len <= xr - xl) {
            len += sp + words[k].len;
            line.push(words[k++]);
          }
          lines.push({ y, x: centred ? ax : xl, line, len });
        }
        if (k < words.length) continue;
        // and the last line below it
        const last = lines[lines.length - 1];
        const [bl, br] = span(run(last.y - asc, last.y + desc + P));
        if (br - bl < last.len) continue;
        if (!centred) last.x = bl;
        // near the middle of the title's place; along the edge, as few steps in the left margin as the field allows
        const mid = (y0 - asc + last.y + desc) / 2, x0 = Math.min(...lines.map((l) => l.x));
        const score = Math.abs(mid - want) + lines.reduce((a, l) => a + (l.x - x0) / 2, 0);
        if (!best || score < best.score) best = { score, lines, centred };
      }
      return best;
    };
    const best = fit(true) || fit(false);
    if (best) out[fs] = best;
  }
  probe.remove();
  return { g, out };
}

const markup = ({ out }, fs) => {
  const { lines, centred } = out[fs];
  const text = ({ x, y, line }) =>
    `<text x="${x.toFixed(1)}" y="${y.toFixed(1)}"${line[0].c ? ' class="b"' : ""}>` +
    line.map((wd) => wd.w).join(" ").replaceAll("\u00a0", "&nbsp;") + "</text>";
  return `<g class="say${centred ? "" : " flow"}">` + lines.map(text).join("") + "</g>";
};

await document.fonts.ready;
const faces = [...document.querySelectorAll(".face")];
const all = faces.map(plans);
const fs = SIZES.find((z) => all.every((p) => p.out[z]));
if (!fs) console.log("No size from 15px to 12px fits all three texts: make one shorter.");
else {
  console.log(`font-size: ${fs}px`);
  faces.forEach((f, i) => console.log(f.dataset.f + ":\n" + markup(all[i], fs)));
}
