package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Détail d'un combat pour la page Historique : dégâts, boons et positions,
// tirés du JSON d'Elite Insights gardé sur disque, en beaucoup plus léger.
// Tout ce qui peut manquer dans ce JSON est nul ou vide, jamais une erreur.

// tranchesMax borne les histogrammes : 2 s par tranche pour un combat de 10
// minutes. Le site regroupe des tranches si l'écran est étroit.
const tranchesMax = 300

type Details struct {
	DureeMS  int64           `json:"duree_ms"`
	PasMS    int64           `json:"pas_ms"` // durée d'une tranche ; la dernière peut être plus courte
	Cibles   []GroupeCibles  `json:"cibles"`
	Defiance bool            `json:"defiance"` // faux si Elite Insights n'en dit rien
	Joueurs  []JoueurDetails `json:"joueurs"`
	Boons    []Boon          `json:"boons"`
	Replay   *Replay         `json:"replay"`
}

// GroupeCibles réunit les ennemis de même nom, dans la langue du log.
type GroupeCibles struct {
	Nom       string `json:"nom"`
	Nombre    int    `json:"nombre"`
	Principal bool   `json:"principal"`
	// Ce qu'Elite Insights compte dans le total sans dire sur quel ennemi.
	Autres bool `json:"autres"`
}

type JoueurDetails struct {
	Joueur
	Degats   []*Quantite `json:"degats"`   // dans l'ordre des cibles, nul si rien
	Defiance []*Quantite `json:"defiance"` // de même
}

type Quantite struct {
	Total     float64   `json:"total"`
	Evolution []float64 `json:"evolution"` // quantité de chaque tranche ; nul si inconnue
}

// Mesure d'un boon : cumuls moyens s'il est cumulable, sinon % du temps.
type Mesure struct {
	Valeur    float64   `json:"valeur"`
	Presence  float64   `json:"presence,omitempty"` // cumulable : % du temps avec au moins un cumul
	Evolution []float64 `json:"evolution"`
}

// Dons d'un joueur. Groupe et escouade sont des moyennes par autre joueur, sans lui.
type Dons struct {
	Soi      *Mesure `json:"soi"`
	Groupe   *Mesure `json:"groupe"`
	Escouade *Mesure `json:"escouade"`
}

type Boon struct {
	ID        int       `json:"id"`
	Nom       string    `json:"nom"` // en anglais
	Cumulable bool      `json:"cumulable"`
	Recus     []*Mesure `json:"recus"` // dans l'ordre des joueurs
	Donnes    []Dons    `json:"donnes"`
}

// Replay : positions en pixels du plan d'Elite Insights, y vers le bas.
type Replay struct {
	Largeur        float64     `json:"largeur"`
	Hauteur        float64     `json:"hauteur"`
	PixelsParUnite float64     `json:"pixels_par_unite"` // unité de distance du jeu
	PasMS          int64       `json:"pas_ms"`
	Acteurs        []Acteur    `json:"acteurs"`
	Mecaniques     []Mecanique `json:"mecaniques"`
}

// Mecanique propre au combat. Elite Insights n'en donne pas le lieu, seulement
// qui elle touche : elle se montre à la position de cet acteur.
type Mecanique struct {
	Nom         string     `json:"nom"` // en anglais, comme la description
	Description string     `json:"description"`
	Evenements  [][2]int64 `json:"evenements"` // instant, rang de l'acteur
}

// mecaniquesCommunes : premier octet de l'identifiant qu'Elite Insights donne
// aux mécaniques de tous les combats (à terre, repoussé, boon peut-être manqué…).
const mecaniquesCommunes = 0x01

type Acteur struct {
	Joueur    *int         `json:"joueur"` // rang dans joueurs, nul pour un ennemi
	Nom       string       `json:"nom"`
	Principal bool         `json:"principal"`
	DebutMS   int64        `json:"debut_ms"` // instant de la première position
	FinMS     int64        `json:"fin_ms"`
	Positions []float64    `json:"positions"` // x, y, x, y…
	ATerre    [][2]int64   `json:"a_terre"`
	Mort      [][2]int64   `json:"mort"`
	Absent    [][2]int64   `json:"absent"`
	Vie       [][2]float64 `json:"vie"` // instant, % ; cibles principales seulement
}

type etatsEI [][2]float64 // instant en ms, valeur tenue jusqu'au suivant

type buffsEI []struct {
	ID       int `json:"id"`
	BuffData []struct {
		Uptime     float64 `json:"uptime"`
		Presence   float64 `json:"presence"`
		Generation float64 `json:"generation"`
	} `json:"buffData"`
	States    etatsEI            `json:"states"`
	ParSource map[string]etatsEI `json:"statesPerSource"` // par nom de personnage
}

type replayEI struct {
	Start     int64        `json:"start"`
	End       int64        `json:"end"`
	Positions [][2]float64 `json:"positions"`
	Dead      [][2]int64   `json:"dead"`
	Down      [][2]int64   `json:"down"`
	DC        [][2]int64   `json:"dc"`
}

type degatsEI []struct {
	Damage   float64  `json:"damage"`
	Defiance *float64 `json:"breakbarDamage"`
}

type detailsEI struct {
	DurationMS int64 `json:"durationMS"`
	Meta       *struct {
		InchToPixel float64   `json:"inchToPixel"`
		PollingRate int64     `json:"pollingRate"`
		Sizes       []float64 `json:"sizes"`
	} `json:"combatReplayMetaData"`
	BuffMap map[string]struct {
		Name           string `json:"name"`
		Classification string `json:"classification"`
		Stacking       bool   `json:"stacking"`
	} `json:"buffMap"`
	TriggerID int `json:"triggerID"`
	Mechanics []struct {
		ID          int64  `json:"id"`
		FullName    string `json:"fullName"`
		Description string `json:"description"`
		Data        []struct {
			Time  int64  `json:"time"`
			Actor string `json:"actor"`
		} `json:"mechanicsData"`
	} `json:"mechanics"`
	Phases []struct {
		TargetPriorities map[int]string `json:"targetPriorities"`
	} `json:"phases"`
	Targets []struct {
		ID     int          `json:"id"`
		Name   string       `json:"name"`
		IsFake bool         `json:"isFake"`
		Vie    [][2]float64 `json:"healthPercents"`
		Replay *replayEI    `json:"combatReplayData"`
	} `json:"targets"`
	Players []struct {
		Account          string        `json:"account"`
		Name             string        `json:"name"`
		Profession       string        `json:"profession"`
		Group            int           `json:"group"`
		IsFake           bool          `json:"isFake"`
		FriendlyNPC      bool          `json:"friendlyNPC"`
		DpsAll           degatsEI      `json:"dpsAll"`         // par phase
		DpsTargets       []degatsEI    `json:"dpsTargets"`     // par cible, puis par phase
		Damage1S         [][]float64   `json:"damage1S"`       // par phase, cumul à chaque seconde
		TargetDamage1S   [][][]float64 `json:"targetDamage1S"` // par cible, puis par phase
		Defiance1S       [][]float64   `json:"breakbarDamage1S"`
		TargetDefiance1S [][][]float64 `json:"targetBreakbarDamage1S"`
		Recus            buffsEI       `json:"buffUptimes"`      // la première entrée de buffData couvre tout le combat
		Soi              buffsEI       `json:"selfBuffs"`        //
		Groupe           buffsEI       `json:"groupBuffs"`       // sans le joueur
		Escouade         buffsEI       `json:"squadBuffs"`       // sans le joueur
		Replay           *replayEI     `json:"combatReplayData"` //
	} `json:"players"`
}

func (b buffsEI) valeur(id int) (uptime, presence, generation float64, trouve bool) {
	for _, x := range b {
		if x.ID == id && len(x.BuffData) > 0 {
			d := x.BuffData[0]
			return d.Uptime, d.Presence, d.Generation, true
		}
	}
	return
}

func arrondi(v float64, decimales int) float64 {
	p := math.Pow10(decimales)
	return math.Round(v*p) / p
}

// pasDeTranche est la plus petite durée « ronde » qui donne au plus tranchesMax tranches.
func pasDeTranche(duree int64) int64 {
	for _, s := range []int64{1, 2, 3, 5, 10, 15, 20, 30, 60} {
		if duree <= s*1000*tranchesMax {
			return s * 1000
		}
	}
	return (duree/(60000*tranchesMax) + 1) * 60000
}

// ajouterMoyennes ajoute à chaque tranche la valeur moyenne de l'état, fois poids.
func ajouterMoyennes(tranches []float64, e etatsEI, pas, duree int64, poids float64) {
	for i, x := range e {
		debut, fin := max(0, x[0]), float64(duree)
		if i+1 < len(e) {
			fin = min(fin, e[i+1][0])
		}
		for debut < fin && x[1] != 0 {
			k := int(debut) / int(pas)
			bord := min(float64(int64(k+1)*pas), float64(duree))
			tranches[k] += x[1] * poids * (min(fin, bord) - debut) / (bord - float64(int64(k)*pas))
			debut = bord
		}
	}
}

// parTranche dérive un cumul, donné à chaque seconde puis à la fin du combat.
func parTranche(cumul []float64, pas, duree int64, n int) []float64 {
	if len(cumul) < 2 {
		return nil
	}
	t := make([]float64, n)
	avant := 0.0 // et non cumul[0] : les premiers coups y sont déjà
	for i := range t {
		fin := min(int64(i+1)*pas, duree)
		c := cumul[min(int((fin+999)/1000), len(cumul)-1)]
		t[i] = arrondi(c-avant, 1)
		avant = c
	}
	return t
}

func (q *Quantite) ajouter(x Quantite, signe float64) {
	q.Total = arrondi(q.Total+signe*x.Total, 1)
	if q.Evolution == nil || x.Evolution == nil {
		q.Evolution = nil
		return
	}
	for i := range q.Evolution {
		q.Evolution[i] = arrondi(q.Evolution[i]+signe*x.Evolution[i], 1)
	}
}

// repartir somme les quantités par groupe de cibles. Le dernier groupe reçoit le
// reste du total, sauf si les données d'Elite Insights se contredisent.
func repartir(total Quantite, cibles []Quantite, groupe []int, nombre int) []*Quantite {
	r := make([]*Quantite, nombre)
	reste := Quantite{total.Total, slices.Clone(total.Evolution)}
	for c, q := range cibles {
		g := groupe[c]
		if g < 0 || q.Total == 0 {
			continue
		}
		if r[g] == nil {
			r[g] = &Quantite{Evolution: make([]float64, len(q.Evolution))}
		}
		r[g].ajouter(q, 1)
		reste.ajouter(q, -1)
	}
	if reste.Total > 0 && (reste.Evolution == nil || slices.Min(reste.Evolution) >= 0) {
		r[nombre-1] = &reste
	}
	return r
}

// Elite Insights ajoute aux ennemis de même nom leur place (« NW ») et leur rang.
var rangEI = regexp.MustCompile(`( (N|S|E|W|NE|NW|SE|SW))?( \d+)?$`)

// intervalles borne au combat ceux d'EI, dont certains commencent ou finissent « à l'infini ».
func intervalles(l [][2]int64, duree int64) [][2]int64 {
	r := [][2]int64{}
	for _, x := range l {
		if a, b := max(0, x[0]), min(duree, x[1]); b > a {
			r = append(r, [2]int64{a, b})
		}
	}
	return r
}

func detailler(brut []byte) (*Details, error) {
	var e detailsEI
	if err := json.Unmarshal(brut, &e); err != nil {
		return nil, err
	}
	duree := e.DurationMS
	if duree <= 0 {
		return nil, errors.New("durée du combat absente")
	}
	pas := pasDeTranche(duree)
	n := int((duree + pas - 1) / pas)
	d := &Details{DureeMS: duree, PasMS: pas, Cibles: []GroupeCibles{}, Joueurs: []JoueurDetails{}, Boons: []Boon{}}

	ids := make([]int, len(e.Targets))
	for i, t := range e.Targets {
		ids[i] = t.ID
	}
	var priorites map[int]string
	if len(e.Phases) > 0 {
		priorites = e.Phases[0].TargetPriorities
	}
	principale := ciblesPrincipales(e.TriggerID, ids, priorites)

	joueurs := e.Players[:0]
	for _, j := range e.Players {
		if !j.IsFake && !j.FriendlyNPC {
			joueurs = append(joueurs, j)
		}
	}
	groupe := make([]int, len(e.Targets))      // -1 : cible fictive, comptée avec le reste
	for _, tour := range []bool{true, false} { // les boss d'abord
		for i, t := range e.Targets {
			if t.IsFake {
				groupe[i] = -1
			} else if principale(i) == tour {
				nom := t.Name
				if court := rangEI.ReplaceAllString(nom, ""); court != "" {
					nom = court
				}
				g := slices.IndexFunc(d.Cibles, func(c GroupeCibles) bool { return c.Nom == nom && c.Principal == tour })
				if g < 0 {
					g = len(d.Cibles)
					d.Cibles = append(d.Cibles, GroupeCibles{Nom: nom, Principal: tour})
				}
				d.Cibles[g].Nombre++
				groupe[i] = g
			}
		}
	}
	d.Cibles = append(d.Cibles, GroupeCibles{Autres: true})
	for _, j := range joueurs {
		var degats, defiance Quantite
		if len(j.DpsAll) > 0 {
			degats.Total = j.DpsAll[0].Damage
			if v := j.DpsAll[0].Defiance; v != nil {
				defiance.Total, d.Defiance = *v, true
			}
		}
		if len(j.Damage1S) > 0 {
			degats.Evolution = parTranche(j.Damage1S[0], pas, duree, n)
		}
		if len(j.Defiance1S) > 0 {
			defiance.Evolution = parTranche(j.Defiance1S[0], pas, duree, n)
		}
		degatsPar, defiancePar := make([]Quantite, len(e.Targets)), make([]Quantite, len(e.Targets))
		for c := range e.Targets {
			if c < len(j.DpsTargets) && len(j.DpsTargets[c]) > 0 {
				degatsPar[c].Total = j.DpsTargets[c][0].Damage
				if v := j.DpsTargets[c][0].Defiance; v != nil {
					defiancePar[c].Total = *v
				}
			}
			if c < len(j.TargetDamage1S) && len(j.TargetDamage1S[c]) > 0 {
				degatsPar[c].Evolution = parTranche(j.TargetDamage1S[c][0], pas, duree, n)
			}
			if c < len(j.TargetDefiance1S) && len(j.TargetDefiance1S[c]) > 0 {
				defiancePar[c].Evolution = parTranche(j.TargetDefiance1S[c][0], pas, duree, n)
			}
		}
		d.Joueurs = append(d.Joueurs, JoueurDetails{
			Joueur:   Joueur{j.Account, j.Name, j.Profession, j.Group},
			Degats:   repartir(degats, degatsPar, groupe, len(d.Cibles)),
			Defiance: repartir(defiance, defiancePar, groupe, len(d.Cibles)),
		})
	}
	// Sans reste, pas d'entrée « autres ».
	if dernier := len(d.Cibles) - 1; !slices.ContainsFunc(d.Joueurs, func(j JoueurDetails) bool {
		return j.Degats[dernier] != nil || j.Defiance[dernier] != nil
	}) {
		d.Cibles = d.Cibles[:dernier]
		for i := range d.Joueurs {
			d.Joueurs[i].Degats, d.Joueurs[i].Defiance = d.Joueurs[i].Degats[:dernier], d.Joueurs[i].Defiance[:dernier]
		}
	}

	// Une carte par joueur évite de reparcourir ses buffs pour chaque don.
	etats := make([]map[int]int, len(joueurs))
	vus := map[int]bool{}
	for i, j := range joueurs {
		etats[i] = map[int]int{}
		for k, b := range j.Recus {
			etats[i][b.ID] = k
			vus[b.ID] = true
		}
	}
	for cle, infos := range e.BuffMap {
		id, err := strconv.Atoi(strings.TrimPrefix(cle, "b"))
		if err != nil || infos.Classification != "Boon" || !vus[id] {
			continue
		}
		b := Boon{ID: id, Nom: infos.Name, Cumulable: infos.Stacking}
		echelle, decimales := 100.0, 1
		if b.Cumulable {
			echelle, decimales = 1, 2
		}
		mesure := func(valeur, presence float64, ajouter func([]float64) bool) *Mesure {
			m := &Mesure{Valeur: valeur, Presence: presence}
			t := make([]float64, n)
			if ajouter(t) {
				for i := range t {
					t[i] = arrondi(t[i], decimales)
				}
				m.Evolution = t
			}
			return m
		}
		for i, j := range joueurs {
			// Reçus
			if k, ok := etats[i][id]; ok {
				uptime, presence, _, _ := j.Recus.valeur(id)
				b.Recus = append(b.Recus, mesure(uptime, presence, func(t []float64) bool {
					ajouterMoyennes(t, j.Recus[k].States, pas, duree, echelle)
					return len(j.Recus[k].States) > 0
				}))
			} else {
				b.Recus = append(b.Recus, nil)
			}
			// Donnés : ce que chaque receveur tient de ce joueur.
			dons := func(total buffsEI, admis func(r int) bool) *Mesure {
				_, _, generation, ok := total.valeur(id)
				if !ok {
					return nil
				}
				return mesure(generation, 0, func(t []float64) (trouve bool) {
					nombre := 0
					for r := range joueurs {
						if admis(r) {
							nombre++
						}
					}
					for r := range joueurs {
						if k, ok := etats[r][id]; ok && admis(r) {
							s := joueurs[r].Recus[k].ParSource
							trouve = trouve || s != nil
							ajouterMoyennes(t, s[j.Name], pas, duree, echelle/float64(nombre))
						}
					}
					return
				})
			}
			b.Donnes = append(b.Donnes, Dons{
				Soi:      dons(j.Soi, func(r int) bool { return r == i }),
				Groupe:   dons(j.Groupe, func(r int) bool { return r != i && joueurs[r].Group == j.Group }),
				Escouade: dons(j.Escouade, func(r int) bool { return r != i }),
			})
		}
		d.Boons = append(d.Boons, b)
	}

	if m := e.Meta; m != nil && m.PollingRate > 0 && m.InchToPixel > 0 && len(m.Sizes) == 2 && m.Sizes[0] > 0 && m.Sizes[1] > 0 {
		r := &Replay{Largeur: m.Sizes[0], Hauteur: m.Sizes[1], PixelsParUnite: m.InchToPixel, PasMS: m.PollingRate, Acteurs: []Acteur{}}
		acteur := func(c *replayEI, nom string) {
			if c == nil || len(c.Positions) == 0 {
				return
			}
			a := Acteur{Nom: nom, FinMS: min(duree, c.End),
				// EI relève les positions aux multiples du pas compris entre début et fin.
				DebutMS: (max(0, c.Start) + r.PasMS - 1) / r.PasMS * r.PasMS,
				ATerre:  intervalles(c.Down, duree), Mort: intervalles(c.Dead, duree), Absent: intervalles(c.DC, duree)}
			for _, p := range c.Positions {
				a.Positions = append(a.Positions, arrondi(p[0], 1), arrondi(p[1], 1))
			}
			r.Acteurs = append(r.Acteurs, a)
		}
		for i, t := range e.Targets {
			avant := len(r.Acteurs)
			if !t.IsFake {
				acteur(t.Replay, t.Name)
			}
			if len(r.Acteurs) > avant && principale(i) {
				r.Acteurs[avant].Principal, r.Acteurs[avant].Vie = true, t.Vie
			}
		}
		positions := false
		for i, j := range joueurs {
			avant := len(r.Acteurs)
			acteur(j.Replay, j.Name)
			if len(r.Acteurs) > avant {
				r.Acteurs[avant].Joueur, positions = &i, true
			}
		}
		if positions {
			r.Mecaniques = []Mecanique{}
			for _, m := range e.Mechanics {
				if m.ID>>24 == mecaniquesCommunes {
					continue
				}
				x := Mecanique{Nom: m.FullName, Description: m.Description}
				for _, v := range m.Data {
					// Le seul acteur de ce nom présent à cet instant ; sinon, le lieu est inconnu.
					trouve, nombre := 0, 0
					for i, a := range r.Acteurs {
						if a.Nom == v.Actor && v.Time >= a.DebutMS && v.Time <= a.FinMS {
							trouve, nombre = i, nombre+1
						}
					}
					if nombre == 1 && v.Time <= duree {
						x.Evenements = append(x.Evenements, [2]int64{v.Time, int64(trouve)})
					}
				}
				if len(x.Evenements) > 0 {
					r.Mecaniques = append(r.Mecaniques, x)
				}
			}
			d.Replay = r
		}
	}
	return d, nil
}

var (
	errCombat  = refus{http.StatusNotFound, "combat", "combat inconnu"}
	errDetails = refus{http.StatusNotFound, "details", "le détail de ce combat n'est pas disponible"}
)

// combatLisible rend un combat si ce jeton peut le lire. Un combat interdit
// répond comme un combat inconnu.
func (a *API) combatLisible(ctx context.Context, j Jeton, id int64) (Combat, error) {
	guildes, err := a.guildesLisibles(ctx, j)
	if err != nil {
		return Combat{}, err
	}
	c, err := lireCombat(a.base.QueryRow(ctx, "SELECT "+colonnesCombat+" FROM combats WHERE id = $1 AND ($2 OR "+combatVisible(3)+")",
		id, j.Compte == nil, guildes))
	if errors.Is(err, pgx.ErrNoRows) {
		err = errCombat
	}
	return c, err
}

func (a *API) details(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := a.combatLisible(ctx, jetonDe(r), identifiant(r))
	if err != nil {
		a.echec(w, r, err)
		return
	}
	var chemin *string
	if err := a.base.QueryRow(ctx, "SELECT l.chemin_json FROM combats c JOIN logs l ON l.id = c.log_id WHERE c.id = $1", c.ID).
		Scan(&chemin); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.interne(w, r, err)
		return
	}
	if chemin == nil || *chemin == "" {
		a.echec(w, r, errDetails)
		return
	}
	d, err := a.lireDetails(ctx, *chemin)
	if errors.Is(err, fs.ErrNotExist) {
		err = errDetails
	}
	if err != nil {
		a.echec(w, r, err)
		return
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		repondre(w, http.StatusOK, d)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(w)
	json.NewEncoder(z).Encode(d)
	z.Close()
}

// lireDetails : un JSON de raid décompressé prend beaucoup de mémoire, donc un à la fois.
func (a *API) lireDetails(ctx context.Context, chemin string) (*Details, error) {
	select {
	case a.lectures <- struct{}{}:
		defer func() { <-a.lectures }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	brut, err := lireGzip(a.base.absolu(chemin))
	if err != nil {
		return nil, err
	}
	return detailler(brut)
}

func lireGzip(chemin string) ([]byte, error) {
	f, err := os.Open(chemin)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}
