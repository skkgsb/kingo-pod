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
const show = (os) => {
  root.dataset.os = os;
  picks.forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.pick === os)));
};
picks.forEach((b) =>
  b.addEventListener("click", () => {
    show(b.dataset.pick);
    keep("kp-os", b.dataset.pick);
  }),
);
show(root.dataset.os);

// A link to a part for the other laptop shows that laptop, for this visit.
// (<html> has a data-os too, so closest() always finds one.)
const follow = () => {
  let id = location.hash.slice(1);
  try {
    id = decodeURIComponent(id);
  } catch (e) {} // a broken address stays as it is
  const target = document.getElementById(id);
  const os = target?.closest("[data-os]").dataset.os;
  if (os && os !== root.dataset.os) {
    show(os);
    target.scrollIntoView();
  }
};
addEventListener("hashchange", follow);
follow();

// Ask an AI (src/components/AskAI.astro): Gemini's button copies the first
// message, and the last one copies all guides. Gemini opens only once the
// message is copied, so that nobody pastes something else there. Its link
// stays below the buttons, for a browser that stops the new tab.
const said = document.querySelector("[data-ask-status]");
const gemini = document.querySelector("[data-copy]");
gemini.addEventListener("click", async (e) => {
  e.preventDefault();
  const link = Object.assign(document.createElement("a"), { href: gemini.href, target: "_blank", rel: "noopener", textContent: "Open Gemini" });
  try {
    await navigator.clipboard.writeText(gemini.dataset.copy);
    said.replaceChildren("The first message is copied. Paste it into Gemini. ", link);
    open(gemini.href, "_blank", "noopener");
  } catch (err) {
    said.replaceChildren(`Your browser did not copy the first message. Copy it from here: ${gemini.dataset.copy} `, link);
  }
});
// The text of the file goes to the clipboard as a promise, since Safari lets
// a click write there only at once. A browser that refuses opens the file.
document.querySelector("[data-copy-file]").addEventListener("click", async (e) => {
  const file = new URL(e.currentTarget.dataset.copyFile).pathname;
  const text = fetch(file).then(async (r) => {
    if (!r.ok) throw new Error(r.status);
    return new Blob([await r.text()], { type: "text/plain" });
  });
  try {
    await navigator.clipboard.write([new ClipboardItem({ "text/plain": text })]);
    said.textContent = "All guides are copied. Paste them into a chat with your AI, then ask your question.";
  } catch (err) {
    location.href = file;
  }
});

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
