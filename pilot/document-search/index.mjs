// Makes qmd's index of /work/text: the words and the vectors.
import { spawnSync } from "node:child_process";
import { writeFileSync } from "node:fs";

const qmd = (...args) => {
  const r = spawnSync("qmd", args, { stdio: ["ignore", "inherit", "inherit"] });
  if (r.status !== 0) process.exit(r.status ?? 1);
};
const has = spawnSync("qmd", ["collection", "show", "docs"], { stdio: "ignore" }).status === 0;
const start = Date.now();
if (!has) qmd("collection", "add", "/work/text", "--name", "docs");
qmd("update");
qmd("embed");
writeFileSync("/work/index.json", JSON.stringify({ seconds: (Date.now() - start) / 1000 }));
