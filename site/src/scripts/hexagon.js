// The sides of the hexagon: pointed at, clicked or reached with Tab, a side
// grows a little and shows its text in place of its icon and title, one
// side at a time. The lines of the texts are fixed in index.astro
// (scripts/hexagon-layout.js lays them out).
const faces = document.querySelectorAll(".face");
faces.forEach((f) => {
  const show = () => {
    faces.forEach((o) => o.classList.toggle("on", o === f));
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
