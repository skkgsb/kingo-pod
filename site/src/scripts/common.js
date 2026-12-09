// What every page does. The theme and the laptop are set before the first
// paint, in Page.astro; here they are switched and kept for the next page.
const root = document.documentElement;
const keep = (key, value) => {
  try {
    localStorage.setItem(key, value);
  } catch (e) {}
};

// Light or dark.
document.getElementById("theme").addEventListener("click", () => {
  const dark = root.dataset.theme ? root.dataset.theme === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
  root.dataset.theme = dark ? "light" : "dark";
  keep("kp-theme", root.dataset.theme);
});

// Mac or Windows.
const picks = document.querySelectorAll("[data-pick]");
const pressed = () => picks.forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.pick === root.dataset.os)));
picks.forEach((b) =>
  b.addEventListener("click", () => {
    root.dataset.os = b.dataset.pick;
    keep("kp-os", b.dataset.pick);
    pressed();
  }),
);
pressed();

// Every shell line of a guide gets a Copy button, as the lines of the
// landing page have: each is one line, to be pasted whole.
for (const code of document.querySelectorAll(".prose pre > code.language-sh")) {
  const pre = code.parentElement;
  const box = document.createElement("div");
  box.className = "cmd";
  pre.replaceWith(box);
  const button = document.createElement("button");
  button.type = "button";
  button.dataset.copy = code.textContent.trim();
  button.textContent = "Copy";
  box.append(code, button);
}

document.querySelectorAll("button[data-copy]").forEach((b) =>
  b.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(b.dataset.copy);
      b.textContent = "Copied";
    } catch (e) {
      b.textContent = "Select it";
    }
    setTimeout(() => (b.textContent = "Copy"), 1400);
  }),
);
