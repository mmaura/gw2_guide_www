// Keeps a bar visible while scrolling, alone or in an iframe.
// Alone, "position: sticky" is enough. In an iframe grown to the height of the content, the host page is what
// scrolls and the document does not know it. IntersectionObserver does take all the parent windows
// into account, even of another origin: the visible part of an element gives the offset to apply.
export function keepVisible(bar, area) {
  if (window.self === window.top) return () => {};
  let tracker = null, until = 0, offset = 0, stopped = false;

  // A new observer always answers once: it is used to read the position, frame after frame.
  function readPosition() {
    tracker?.disconnect();
    tracker = new IntersectionObserver(([e]) => {
      if (stopped) return;
      // Off screen, the bar goes back to its place.
      place(e.isIntersecting ? e.intersectionRect.top : -Infinity, e.boundingClientRect);
      if (performance.now() < until) readPosition();
    });
    tracker.observe(area);
  }
  function place(top, frame) {
    const b = bar.getBoundingClientRect();
    const d = Math.round(Math.max(0, Math.min(top - (b.top - offset), frame.bottom - b.height - (b.top - offset))));
    if (Math.abs(d - offset) < 1) return;
    until = performance.now() + 300; // it moves: keep tracking
    offset = d;
    bar.style.transform = d ? `translateY(${d}px)` : "";
  }
  const track = () => {
    const slept = performance.now() >= until;
    until = performance.now() + 300;
    if (slept) readPosition();
  };

  // Invisible ticks, every 200 px, signal that an edge of the screen goes by: every 4 px.
  const ticks = document.createElement("div");
  ticks.className = "milestones";
  ticks.setAttribute("aria-hidden", "true");
  area.append(ticks);
  const observer = new IntersectionObserver(track, { threshold: Array.from({ length: 51 }, (_, i) => i / 50) });
  const resizeObserver = new ResizeObserver(() => {
    const n = Math.ceil(area.getBoundingClientRect().height / 200);
    while (ticks.childElementCount > n) { observer.unobserve(ticks.lastChild); ticks.lastChild.remove(); }
    while (ticks.childElementCount < n) { const j = document.createElement("i"); ticks.append(j); observer.observe(j); }
    track();
  });
  resizeObserver.observe(area);

  // The host page ignores "scroll-margin": an element reached with the keyboard can stop under the bar.
  // An anchor placed higher than it makes the page scroll by as much.
  let timer = 0;
  const reveal = ({ target }) => {
    clearTimeout(timer);
    if (bar.contains(target) || !target.matches(":focus-visible")) return;
    timer = setTimeout(() => {
      const b = bar.getBoundingClientRect(), c = target.getBoundingClientRect();
      if (document.activeElement !== target || c.top >= b.bottom || c.bottom <= b.top) return;
      const anchor = document.createElement("i");
      anchor.style.cssText = `position:absolute;left:0;width:1px;height:1px;top:${c.top - area.getBoundingClientRect().top - b.height - 10}px`;
      area.append(anchor);
      anchor.scrollIntoView({ block: "nearest", inline: "nearest" });
      anchor.remove();
    }, 60); // the time for the bar to have followed
  };
  area.addEventListener("focusin", reveal);
  return () => { stopped = true; clearTimeout(timer); area.removeEventListener("focusin", reveal); tracker?.disconnect(); observer.disconnect(); resizeObserver.disconnect(); ticks.remove(); };
}
