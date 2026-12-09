// The sides of the hexagon: pointed at, clicked or reached with Tab, a side
// grows a little and shows its text in its own field, in place of its icon
// and title. The text is centred on the title's axis where it fits so;
// else each line starts at the field's edge and the text flows around the
// ring. The lines are laid out once, when the fonts are there.

// [class, text]: "b" is the bold lead, which gets a line of its own.
const SAY = {
  agent: [
    ["b", "You decide what to build."],
    ["", "Claude Code can help. It knows the course material, and it writes and runs code."],
  ],
  apps: [
    ["b", "You build with the course's apps."],
    ["", "Claude Code can help you build and run workflows. It reads the course's data and writes only to new tables."],
  ],
  project: [
    ["b", "You decide what goes in your project."],
    ["", "Claude Code can read and write your project's files. The course material is read only."],
  ],
};

const NS = "http://www.w3.org/2000/svg";
const SIZES = [15, 14.5, 14, 13.5, 13, 12.5, 12];
const P = 11; // room to the field's edge, beyond its line

// For one side: at each size, the lines of its text, or nothing where the
// text does not fit.
function plans(face) {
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
    const words = SAY[face.dataset.f].flatMap(([c, t]) =>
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

function draw({ g, out }, fs) {
  g.style.fontSize = fs + "px";
  const { lines, centred } = out[fs];
  for (const { y, x, line } of lines) {
    const t = document.createElementNS(NS, "text");
    if (!centred) t.style.textAnchor = "start"; // the stylesheet centres text in a side
    t.setAttribute("x", x.toFixed(1));
    t.setAttribute("y", y.toFixed(1));
    line.forEach((wd, i) => {
      const s = document.createElementNS(NS, "tspan");
      if (wd.c) s.setAttribute("class", wd.c);
      s.textContent = (i ? " " : "") + wd.w;
      t.appendChild(s);
    });
    g.appendChild(t);
  }
}

const faces = document.querySelectorAll(".face");
// one size for all three sides: the largest at which every text fits
document.fonts.ready.then(() => {
  const all = [...faces].map(plans);
  const fs = SIZES.find((z) => all.every((p) => p.out[z]));
  if (fs) all.forEach((p) => draw(p, fs));
});
faces.forEach((f) => {
  const show = () => {
    document.querySelectorAll(".face.on").forEach((o) => o.classList.remove("on"));
    f.classList.add("on");
  };
  const hide = () => f.classList.remove("on");
  f.addEventListener("mouseenter", show);
  f.addEventListener("mouseleave", hide);
  f.addEventListener("focus", show);
  f.addEventListener("blur", hide);
  f.addEventListener("click", show);
  f.addEventListener("keydown", (e) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      show();
    }
  });
});
