// Asks each question of /questions.txt three times: by its words, by its
// meaning (vectors), and by both in turns. Writes /work/report.html, and
// /work/summary.txt without names or text of the documents.
import { execFileSync } from "node:child_process";
import { cpus } from "node:os";
import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";

const nfc = (s) => s.normalize("NFC");
const { files, gpu: readGpu, ocr, memory: readMemory } = JSON.parse(readFileSync("/work/files.json", "utf8"));
const index = JSON.parse(readFileSync("/work/index.json", "utf8"));
const questions = nfc(readFileSync("/questions.txt", "utf8")).split("\n")
  .map((l) => l.trim()).filter((l) => l && !l.startsWith("#"))
  .map((l) => { const [q, want] = l.split("=>"); return { q: q.trim(), want: (want ?? "").trim().toLowerCase() }; });

for (const { want } of questions) {
  if (want && !Object.values(files).some((f) => f.name.toLowerCase().includes(want))) {
    console.log(`! No file has "${want}" in its name, so its question counts as not found.`);
  }
}

// The words of a question that say something, the longest first; a Korean
// word also without the particle at its end. An agent chooses them better.
const dull = new Set(("a an and are as at be by can do does for from has have how i in is it many much must my of on or our the there this to was we what when where which who why will with you your " +
  "am an auf aus bei bis das dem den der des die diese dürfen ein eine einen einer eines es für gibt haben hat ich im in ist kann man mein mit muss nach oder sie sind über um und uns von vor wann was welche welcher welches wenn wer werden wie wir wird wo zu zum zur").split(" "));
const particle = /^(\p{Script=Hangul}{2,}?)(으로|에서|에게|까지|부터|은|는|이|가|을|를|의|에|로|과|와|도|만)$/u;
const wordsOf = (q) => {
  const out = [];
  for (const w of q.replace(/[^\p{L}\p{N}.\-]+/gu, " ").split(/\s+/)) {
    const word = w.replace(/^[.\-]+|[.\-]+$/g, "");
    if (word.length < 2 || dull.has(word.toLowerCase())) continue;
    out.push(word.match(particle)?.[1] ?? word);
  }
  return [...new Set(out)].sort((a, b) => b.length - a.length);
};
const plain = (q) => q.replace(/["\-]/g, " ").replace(/\s+/g, " ").trim();

// qmd's own mixing counts each word of a question like the whole question, and
// its passage is the one with the same words, not the one that fits. So the
// pilot takes the two plain lists of its library and mixes them itself.
const root = execFileSync("npm", ["root", "-g"], { encoding: "utf8" }).trim();
const { createStore } = await import(pathToFileURL(`${root}/@tobilu/qmd/dist/index.js`));
const store = await createStore({ dbPath: process.env.INDEX_PATH });

// a hit of qmd as a page of the student's file, with the passage
const found = (r, at) => {
  const [, id, page] = r.filepath.match(/([0-9a-f]{12})-(\d+)\.md$/);
  return { key: `${id}-${page}`, name: files[id]?.name ?? id, page: Number(page), at };
};
const texts = new Map();
const pageText = (key) => {
  if (!texts.has(key)) texts.set(key, readFileSync(`/work/text/${key}.md`, "utf8"));
  return texts.get(key);
};
const withText = (h) => {
  const text = pageText(h.key);
  const body = text.indexOf("\n") + 1; // the first line is the file's name
  const from = Math.max(body, text.lastIndexOf("\n", h.at) + 1);
  return { ...h, text: text.slice(from).split("\n").filter((l) => l.trim()).join("\n") };
};

async function byMeaning(q) {
  return (await store.searchVector(plain(q), { limit: 50 })).map((r) => found(r, r.chunkPos ?? 0));
}
// each word on its own; a page counts more the more of the words it has, and
// the higher they put it
async function byWords(q) {
  const score = new Map();
  for (const word of wordsOf(q)) {
    const hits = await store.searchLex(word, { limit: 50 });
    for (const [i, r] of hits.entries()) {
      const h = found(r, 0);
      if (!score.has(h.key)) score.set(h.key, { ...h, points: 0, at: Math.max(0, pageText(h.key).toLowerCase().indexOf(word.toLowerCase())) });
      score.get(h.key).points += 1 / (61 + i);
    }
  }
  return [...score.values()].sort((a, b) => b.points - a.points);
}
// in turns: one by meaning, one by words. Meaning finds what a question asks
// in other words, words find a number or a name; no weight suits both.
const inTurns = (a, b) => {
  const out = new Map();
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    for (const h of [a[i], b[i]]) if (h && !out.has(h.key)) out.set(h.key, h);
  }
  return [...out.values()];
};
const modes = [
  ["words", byWords],
  ["meaning", byMeaning],
  ["both", async (q) => inTurns(await byMeaning(q), await byWords(q))],
];
// The same page in several files (a copy, an older version) is one hit: the
// first of them, with the names of the others.
const once = (hits) => {
  const out = new Map();
  for (const h of hits) {
    const text = pageText(h.key);
    const body = text.slice(text.indexOf("\n")).replace(/\s+/g, " ");
    if (out.has(body)) out.get(body).also.push(h.name);
    else out.set(body, { ...h, also: [] });
  }
  return [...out.values()];
};
async function search(how, q) {
  const start = Date.now();
  const hits = once(await how(q)).slice(0, 10);
  return { seconds: (Date.now() - start) / 1000, hits: hits.map(withText) };
}
const holds = (h, want) => [h.name, ...h.also].some((n) => n.toLowerCase().includes(want));

const warm = await search(byMeaning, "warm up");
const rows = [];
for (const [i, { q, want }] of questions.entries()) {
  const row = { q, want, by: {} };
  for (const [mode, how] of modes) {
    const r = await search(how, q);
    r.rank = want ? r.hits.findIndex((h) => holds(h, want)) + 1 : 0;
    row.by[mode] = r;
  }
  rows.push(row);
  console.log(`  ${i + 1}/${questions.length} ${q}`);
}
const memory = 1024 * Number(readFileSync("/proc/self/status", "utf8").match(/VmHWM:\s+(\d+)/)[1]);
await store.close();

let device = "no";
try {
  const from = createRequire(pathToFileURL(`${root}/@tobilu/qmd/package.json`));
  const { getLlama } = await import(pathToFileURL(from.resolve("node-llama-cpp")));
  const llama = await getLlama({ build: "never", logLevel: "error" });
  device = llama.gpu ? String(llama.gpu) : "no";
  await llama.dispose();
} catch (e) { device = `unknown (${String(e.message).split("\n")[0].slice(0, 80)})`; }

const all = Object.values(files);
const read = all.filter((f) => !f.skipped && !f.error);
const count = (list) => Object.entries(Object.groupBy(list, (f) => f.kind || "none")).map(([k, v]) => `${k} ${v.length}`).join(", ") || "none";
const sum = (list, k) => list.reduce((s, f) => s + (f[k] ?? 0), 0);
const [scanned, others] = [read.filter((f) => f.scans), read.filter((f) => !f.scans && f.pages)];
const rate = (list) => (sum(list, "pages") ? `${sum(list, "pages")} pages, ${(sum(list, "seconds") / sum(list, "pages")).toFixed(1)} s a page` : "none");
const asked = rows.filter((r) => r.want);
const middle = (list) => list.toSorted((a, b) => a - b)[Math.floor(list.length / 2)] ?? 0;
const lines = [
  `Pilot of the document search, ${new Date().toISOString().slice(0, 10)}`,
  `Computer: ${cpus().length} threads, ${cpus()[0]?.model.trim()}; graphics card for reading: ${readGpu ? "yes" : "no"}, for searching: ${device}`,
  `Read: ${read.length} files (${count(read)})`,
  `Not supported yet: ${count(all.filter((f) => f.skipped))}`,
  `Not read, with an error: ${count(all.filter((f) => f.error))}`,
  `Files with scanned pages (${ocr}): ${rate(scanned)}`,
  `Files without: ${rate(others)}`,
  `Memory at most: ${(readMemory / 1e9).toFixed(1)} GB for reading, ${(memory / 1e9).toFixed(1)} GB for searching`,
  `Index: ${index.seconds.toFixed(0)} s for ${sum(read, "characters")} characters`,
  `Questions: ${rows.length}, ${asked.length} of them with the file that has the answer`,
  "",
  "Search by      first  in the first 3  in the first 10  seconds (middle)",
  ...modes.map(([mode]) => {
    const n = (max) => String(asked.filter((r) => r.by[mode].rank && r.by[mode].rank <= max).length);
    return `${mode.padEnd(15)}${n(1).padEnd(7)}${n(3).padEnd(16)}${n(10).padEnd(17)}${middle(rows.map((r) => r.by[mode].seconds)).toFixed(2)}`;
  }),
  `The first search, with loading the models, took ${warm.seconds.toFixed(1)} s.`,
];
writeFileSync("/work/summary.txt", lines.join("\n") + "\n");

const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const title = { words: "By its words", meaning: "By its meaning", both: "By both, in turns" };
const cell = (row, mode) => {
  const { hits, rank } = row.by[mode];
  const place = row.want ? `<p class="${rank ? "yes" : "no"}">${rank ? `the right file is number ${rank}` : "the right file is not in the first 10"}</p>` : "";
  return `<td>${place}<ol>${hits.slice(0, 3).map((h) => `<li${row.want && holds(h, row.want) ? ' class="right"' : ""}><b>${esc(h.name)}</b>${h.page ? `, page ${h.page}` : ""}${h.also.length ? ` <small title="${esc(h.also.join("\n"))}">and the same in ${h.also.length} more</small>` : ""}<blockquote>${esc(h.text.slice(0, 400))}</blockquote></li>`).join("")}</ol></td>`;
};
writeFileSync("/work/report.html", `<!doctype html><html><head><meta charset="utf-8"><title>Pilot of the document search</title><style>
:root{color-scheme:light dark}body{font:16px/1.5 system-ui,sans-serif;max-width:1300px;margin:2rem auto;padding:0 1rem}
table{border-collapse:collapse;width:100%;table-layout:fixed}td,th{vertical-align:top;text-align:left;padding:.6rem;border-top:1px solid #8886}
h2{font-size:1.15rem;margin-top:2.5rem}ol{padding-left:1.2rem;margin:0}li{margin-bottom:.8rem;overflow-wrap:anywhere}li.right>b{text-decoration:underline 3px #2a9d3a}
blockquote{margin:.3rem 0;padding-left:.7rem;border-left:3px solid #8886;white-space:pre-wrap;font-size:.88rem}.yes{color:#2a9d3a}.no{color:#c8452f}pre{overflow:auto;padding:1rem;border:1px solid #8886}
</style></head><body><h1>Pilot of the document search</h1><p>This page holds passages from your documents. It stays on this computer.</p><pre>${esc(lines.join("\n"))}</pre>
${rows.map((r, i) => `<h2>${i + 1}. ${esc(r.q)}</h2>${r.want ? `<p>The answer is in: ${esc(r.want)}</p>` : ""}<table><tr>${modes.map(([m]) => `<th>${title[m]}</th>`).join("")}</tr><tr>${modes.map(([m]) => cell(r, m)).join("")}</tr></table>`).join("\n")}
<h2>Files that the pilot did not read</h2><ul>${all.filter((f) => f.skipped || f.error).map((f) => `<li>${esc(f.name)}: ${f.skipped ? "not supported yet" : esc(f.error)}</li>`).join("") || "<li>none</li>"}</ul>
</body></html>`);
process.exit(0);
