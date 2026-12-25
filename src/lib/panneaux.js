// En iframe à hauteur automatique, une page courte couperait un panneau en surimpression :
// le corps s'agrandit tant qu'un panneau est ouvert.
const panneaux = new Set();
export function ajusterHauteur(panneau) {
  if (panneau) panneaux.add(panneau);
  const ouverts = [...panneaux].filter((p) => !p.hidden);
  const bas = Math.max(0, ...ouverts.map((p) => p.getBoundingClientRect().bottom + scrollY + 16));
  document.body.style.minHeight = bas && document.documentElement.classList.contains("embedded") ? `${Math.ceil(bas)}px` : "";
}
