// In an iframe with automatic height, a short page would cut an overlaid panel off:
// the body grows as long as a panel is open.
const panels = new Set();
export function adjustHeight(panel) {
  if (panel) panels.add(panel);
  const openPanels = [...panels].filter((p) => !p.hidden);
  const bottom = Math.max(0, ...openPanels.map((p) => p.getBoundingClientRect().bottom + scrollY + 16));
  document.body.style.minHeight = bottom && document.documentElement.classList.contains("embedded") ? `${Math.ceil(bottom)}px` : "";
}
