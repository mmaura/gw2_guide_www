# Thème « Les chercheurs d'identités » : intégration en iframe

Consignes pour Claude Code. Le site de ce projet sera affiché dans une iframe sur
`https://vote-guilde.uberjoe01.workers.dev/`. Il doit paraître faire partie de cette page.

Valeurs relevées dans le CSS du site hôte le 25/12/2026. Le thème est sombre uniquement, sans variante claire.

## 1. Variables à copier

```css
:root {
  /* Fonds, du plus profond au plus élevé */
  --bg: #0b0e14;
  --surface: #121722;
  --surface2: #182030;
  --surface3: #1e2738;

  /* Bordures */
  --line: #242d40;
  --line2: #303b52;

  /* Textes */
  --text: #e7e9ef;
  --muted: #8a93a8;
  --faint: #5f687d;

  /* Accent or */
  --gold: #c9a24b;
  --gold2: #e6c97f;
  --gold-bg: rgba(201, 162, 75, .10);

  /* États */
  --up: #3fa66b;
  --up-text: #8fdcae;
  --up-bg: rgba(63, 166, 107, .14);
  --down: #d0574f;
  --down-bg: rgba(208, 87, 79, .14);

  /* Forme et typographie */
  --radius: 12px;
  --shadow: 0 1px 0 rgba(255, 255, 255, .03) inset, 0 8px 24px rgba(0, 0, 0, .25);
  --serif: "Cinzel", Georgia, "Times New Roman", serif;
  --sans: "Inter", system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
}
```

Polices à charger dans le `<head>` (une iframe n'hérite pas de celles de la page hôte) :

```html
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Cinzel:wght@600;700&family=Inter:wght@400;500;600;700&display=swap">
```

## 2. Usage des couleurs

| Élément | Couleur |
|---|---|
| Texte courant | `--text` |
| Texte secondaire, légendes | `--muted` |
| Titres h1 et h2, liens | `--gold2` |
| Bordure au survol et au focus | `--gold` |
| Onglet ou élément actif | fond `--gold-bg`, texte `--gold2`, bordure `rgba(201,162,75,.55)` |
| Champs et boutons secondaires | fond `--surface2`, bordure `--line2` |
| Bouton survolé | fond `--surface3`, bordure `--gold` |
| Texte de succès | `--up-text` sur `--up-bg` |
| Compteur de succès complet (« 5/5 succès ») | `--up-text`, sans fond ni coche ; titres et autres textes inchangés |
| Texte d'erreur | `#f2a39c` sur `--down-bg` |

Règles :

- L'or est un accent : titres, liens, action principale, élément actif. Pas de grands aplats dorés.
- Un seul bouton principal doré par écran ou par bloc.
- Pas de noir pur, de blanc pur en fond, ni de nouvelle couleur d'accent.
- Cinzel sert aux titres seulement, Inter à tout le reste.

### Contrastes calculés

| Texte | sur `--surface` | sur `--surface2` | Verdict (WCAG AA, seuil 4,5) |
|---|---|---|---|
| `--text` | 14,8 | 13,4 | OK |
| `--gold2` | 11,1 | 10,1 | OK |
| `--gold` | 7,5 | 6,8 | OK |
| `--muted` | 5,8 | 5,3 | OK |
| `--up` | 5,9 | 5,3 | OK |
| `--down` | 4,4 | 4,0 | Insuffisant en petit texte : utiliser `#f2a39c` |
| `--faint` | 3,2 | 2,9 | Insuffisant : décoratif ou placeholder seulement |

## 3. Composants de base

```css
*, *::before, *::after { box-sizing: border-box; }

body { margin: 0; color: var(--text); font: 15px/1.6 var(--sans); }

h1, h2 { font-family: var(--serif); font-weight: 700; color: var(--gold2); letter-spacing: .4px; }
h1 { font-size: 21px; line-height: 1.15; margin: 0 0 14px; }
h2 { font-size: 18px; line-height: 1.3; margin: 0 0 14px; }
h3 { font: 600 12px/1 var(--sans); text-transform: uppercase; letter-spacing: 1.6px; color: #b4bccd; margin: 30px 0 12px; }

a { color: var(--gold2); text-underline-offset: 3px; }

.card {
  background: linear-gradient(180deg, rgba(18, 23, 34, .86), rgba(16, 20, 29, .90));
  border: 1px solid var(--line);
  border-radius: var(--radius);
  box-shadow: var(--shadow);
  padding: 20px 22px;
  margin-bottom: 16px;
}

button {
  display: inline-flex; align-items: center; gap: 7px;
  padding: 10px 16px;
  font: 600 14px/1 var(--sans);
  color: var(--text);
  background: var(--surface2);
  border: 1px solid var(--line2);
  border-radius: 9px;
  cursor: pointer;
  transition: background .15s, border-color .15s, color .15s;
}
button:hover { background: var(--surface3); border-color: var(--gold); }
button:disabled { opacity: .45; cursor: default; }

button.primary { background: linear-gradient(180deg, #d8b35c, #b88f38); border-color: #b88f38; color: #17120a; }
button.primary:hover { background: linear-gradient(180deg, #e6c97f, #c9a24b); }

button.danger { background: transparent; color: #f0a7a1; border-color: rgba(208, 87, 79, .35); }
button.danger:hover { background: var(--down-bg); border-color: var(--down); }

input, select, textarea {
  width: 100%;
  padding: 11px 13px;
  font: inherit;
  color: var(--text);
  background: var(--surface2);
  border: 1px solid var(--line2);
  border-radius: 9px;
  color-scheme: dark; /* ici, et pas sur :root : voir section 4 */
}
input::placeholder, textarea::placeholder { color: var(--faint); }

/* Ajout par rapport au site hôte : focus visible au clavier sur tous les éléments */
:is(a, button, input, select, textarea):focus-visible {
  outline: none;
  border-color: var(--gold);
  box-shadow: 0 0 0 3px rgba(201, 162, 75, .45);
}

table { width: 100%; border-collapse: collapse; font-size: 14px; }
td, th { padding: 9px 6px; border-top: 1px solid var(--line); text-align: left; }

.chip { font-size: 12.5px; padding: 4px 10px; border-radius: 99px; background: var(--surface2); border: 1px solid var(--line); color: var(--muted); }
.badge { font: 700 10.5px/1 var(--sans); letter-spacing: .8px; padding: 5px 8px; border-radius: 99px; background: var(--gold); color: #17120a; text-transform: uppercase; }
```

## 4. Fond de l'iframe

Le site hôte affiche un décor (ciel et sol) derrière ses cartes. Deux choix :

**A. Transparent (recommandé)** : le décor reste visible autour des cartes.

```css
html, body { background: transparent; }
```

- Tout texte doit être dans une `.card` : posé directement sur le décor, il serait peu lisible.
- Ne pas mettre `color-scheme: dark` sur `:root`, ni `<meta name="color-scheme" content="dark">`.
  Le site hôte n'en déclare pas, et un schéma différent rend le fond de l'iframe opaque.

**B. Opaque** : si l'iframe est placée dans une carte existante, ou si le site doit aussi être lisible seul.

```css
html, body { background: var(--surface); }
```

Pour gérer les deux cas, activer le fond transparent seulement dans une iframe :

```html
<script>if (window.self !== window.top) document.documentElement.classList.add("embedded");</script>
```

```css
html { background: var(--bg); }
html.embedded, html.embedded body { background: transparent; }
```

## 5. Mise en page

- La colonne centrale de l'hôte fait 920 px maximum, soit environ 880 px utiles. Concevoir de 320 à 880 px.
- L'hôte passe en mobile à 640 px. Dans l'iframe, les media queries mesurent la largeur de l'iframe, pas celle de l'écran.
- Ne pas refaire d'en-tête, de menu ni de pied de page : l'hôte a les siens.
- Éviter `100vh` et `position: fixed`, qui se calent sur l'iframe.
- Respecter `prefers-reduced-motion`.

## 6. Réglages techniques

**Autoriser l'affichage.** Le serveur de ce projet doit envoyer cet en-tête, et ne pas envoyer `X-Frame-Options` :

```
Content-Security-Policy: frame-ancestors 'self' https://vote-guilde.uberjoe01.workers.dev
```

**Hauteur automatique.** À mettre dans ce projet :

```js
if (window.self !== window.top) {
  const send = () => parent.postMessage(
    { type: "guilde-embed-height", height: Math.ceil(document.body.getBoundingClientRect().height) },
    "https://vote-guilde.uberjoe01.workers.dev"
  );
  new ResizeObserver(send).observe(document.body);
}
```

Code à fournir au propriétaire du site hôte (remplacer `https://MON-SITE`) :

```html
<iframe id="embed" src="https://MON-SITE/" title="À COMPLÉTER"
        style="width:100%;border:0;display:block;background:transparent" loading="lazy"></iframe>
<script>
  addEventListener("message", (e) => {
    const f = document.getElementById("embed");
    if (e.origin !== "https://MON-SITE" || e.source !== f.contentWindow) return;
    if (e.data?.type === "guilde-embed-height" && Number.isFinite(e.data.height))
      f.style.height = Math.min(Math.max(e.data.height, 100), 10000) + "px";
  });
</script>
```

**Connexion et stockage.** Si ce projet utilise des cookies ou `localStorage`, le navigateur peut les bloquer
ou les isoler dans l'iframe. Tester sur Chrome, Firefox et Safari.

## 7. À vérifier avant livraison

- [ ] Le décor de l'hôte est visible autour des cartes (choix A)
- [ ] Titres en Cinzel dorés, texte en Inter
- [ ] Aucun texte utile en `--faint`
- [ ] Pas de défilement horizontal à 320 px, ni de double barre de défilement
- [ ] L'iframe se charge sans erreur `frame-ancestors` dans la console
- [ ] Le focus clavier est visible partout
