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

// A link to a part for the other laptop shows that laptop, for this visit.
const follow = () => {
  const target = location.hash && document.getElementById(decodeURIComponent(location.hash.slice(1)));
  const os = target && target.closest("[data-os]").dataset.os; // <html> has one too
  if (os && os !== root.dataset.os) {
    root.dataset.os = os;
    pressed();
    target.scrollIntoView();
  }
};
addEventListener("hashchange", follow);
follow();

// Copy: the command in the same box, on the landing page and in the guides
// (src/lib/guides.mjs makes their boxes).
document.querySelectorAll(".cmd button").forEach((b) =>
  b.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(b.closest(".cmd").querySelector("code").textContent.trim());
      b.textContent = "Copied";
    } catch (e) {
      b.textContent = "Select it";
    }
    setTimeout(() => (b.textContent = "Copy"), 1400);
  }),
);
