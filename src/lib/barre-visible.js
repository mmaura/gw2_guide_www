// Garde une barre visible pendant le défilement, seule ou en iframe.
// Seule, « position: sticky » suffit. En iframe agrandie à la hauteur du contenu, c'est la page hôte qui
// défile et le document ne le sait pas. IntersectionObserver, lui, tient compte de toutes les fenêtres
// parentes, même d'une autre origine : la partie visible d'un élément donne le décalage à appliquer.
export function garderVisible(barre, zone) {
  if (window.self === window.top) return () => {};
  let suivi = null, fin = 0, decalage = 0, arrete = false;

  // Un nouvel observateur répond toujours une fois : il sert à lire la position, image après image.
  function lire() {
    suivi?.disconnect();
    suivi = new IntersectionObserver(([e]) => {
      if (arrete) return;
      // Hors de l'écran, la barre reprend sa place.
      placer(e.isIntersecting ? e.intersectionRect.top : -Infinity, e.boundingClientRect);
      if (performance.now() < fin) lire();
    });
    suivi.observe(zone);
  }
  function placer(haut, cadre) {
    const b = barre.getBoundingClientRect();
    const d = Math.round(Math.max(0, Math.min(haut - (b.top - decalage), cadre.bottom - b.height - (b.top - decalage))));
    if (Math.abs(d - decalage) < 1) return;
    fin = performance.now() + 300; // ça bouge : continuer à suivre
    decalage = d;
    barre.style.transform = d ? `translateY(${d}px)` : "";
  }
  const suivre = () => {
    const dormait = performance.now() >= fin;
    fin = performance.now() + 300;
    if (dormait) lire();
  };

  // Des jalons invisibles, tous les 200 px, signalent qu'un bord de l'écran passe : tous les 4 px.
  const jalons = document.createElement("div");
  jalons.className = "jalons";
  jalons.setAttribute("aria-hidden", "true");
  zone.append(jalons);
  const guetteur = new IntersectionObserver(suivre, { threshold: Array.from({ length: 51 }, (_, i) => i / 50) });
  const hauteur = new ResizeObserver(() => {
    const n = Math.ceil(zone.getBoundingClientRect().height / 200);
    while (jalons.childElementCount > n) { guetteur.unobserve(jalons.lastChild); jalons.lastChild.remove(); }
    while (jalons.childElementCount < n) { const j = document.createElement("i"); jalons.append(j); guetteur.observe(j); }
    suivre();
  });
  hauteur.observe(zone);

  // La page hôte ignore « scroll-margin » : un élément atteint au clavier peut s'arrêter sous la barre.
  // Un repère placé plus haut que lui la fait défiler d'autant.
  let attente = 0;
  const degager = ({ target }) => {
    clearTimeout(attente);
    if (barre.contains(target) || !target.matches(":focus-visible")) return;
    attente = setTimeout(() => {
      const b = barre.getBoundingClientRect(), c = target.getBoundingClientRect();
      if (document.activeElement !== target || c.top >= b.bottom || c.bottom <= b.top) return;
      const repere = document.createElement("i");
      repere.style.cssText = `position:absolute;left:0;width:1px;height:1px;top:${c.top - zone.getBoundingClientRect().top - b.height - 10}px`;
      zone.append(repere);
      repere.scrollIntoView({ block: "nearest", inline: "nearest" });
      repere.remove();
    }, 60); // le temps que la barre ait suivi
  };
  zone.addEventListener("focusin", degager);
  return () => { arrete = true; clearTimeout(attente); zone.removeEventListener("focusin", degager); suivi?.disconnect(); guetteur.disconnect(); hauteur.disconnect(); jalons.remove(); };
}
