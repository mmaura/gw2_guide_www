package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Un combat fictif de 2,5 s, tranches d'une seconde : A et B dans le groupe 1,
// C dans le groupe 2. Pouvoir (740, cumulable) et Célérité (1187).
const detailsFictifs = `{
	"triggerID": 7, "durationMS": 2500,
	"combatReplayMetaData": {"inchToPixel": 0.1, "pollingRate": 300, "sizes": [700, 800], "maps": [{"url": "https://tiers.example/a.png"}]},
	"buffMap": {
		"b740": {"name": "Might", "classification": "Boon", "stacking": true},
		"b1187": {"name": "Quickness", "classification": "Boon"},
		"b717": {"name": "Protection", "classification": "Boon"},
		"b5": {"name": "Autre", "classification": "Other"}},
	"mechanics": [
		{"id": 16777224, "fullName": "Knocked", "mechanicsData": [{"time": 100, "actor": "A"}]},
		{"id": 50462725, "fullName": "Kick", "description": "Coup", "mechanicsData": [{"time": 100, "actor": "A"}, {"time": 200, "actor": "Inconnu"}, {"time": 700, "actor": "Garde NW 1"}, {"time": 100, "actor": "Garde NW 1"}, {"time": 9000, "actor": "A"}]},
		{"id": 50462726, "fullName": "Sans lieu", "mechanicsData": [{"time": 100, "actor": "B"}]}],
	"phases": [{"targetPriorities": {"0": "MAIN", "1": "BLOCKING", "2": "MAIN"}}],
	"targets": [
		{"id": 7, "name": "Boss", "healthPercents": [[0, 100], [2000, 40.5]], "combatReplayData": {"start": 0, "end": 2500, "positions": [[1.26, 2], [3, 4]], "dead": [[2400, 9223372036854775807]], "down": [], "dc": [[-9223372036854775808, -40]]}},
		{"id": 8, "name": "Garde NW 1", "combatReplayData": {"start": 301, "end": 2500, "positions": [[5, 6]]}},
		{"id": 9, "name": "Second boss"},
		{"id": 8, "name": "Garde SE 2"}, {"id": 1, "name": "Repère", "isFake": true}],
	"players": [
		{"account": "PNJ", "name": "PNJ", "friendlyNPC": true},
		{"account": "a.1", "name": "A", "profession": "Herald", "group": 1,
			"dpsAll": [{"damage": 1200, "dps": 480, "breakbarDamage": 350.5}, {"damage": 1, "dps": 1}],
			"dpsTargets": [[{"damage": 600, "breakbarDamage": 300}], [{"damage": 300}], [{"damage": 100}], [{"damage": 50}], [{"damage": 70}]],
			"damage1S": [[20, 120, 550, 1200]],
			"targetDamage1S": [[[20, 20, 300, 600]], [[0, 100, 100, 300]], [[0, 0, 100, 100]], [[0, 0, 50, 50]], [[0, 0, 0, 70]]],
			"breakbarDamage1S": [[0, 0, 350.5, 350.5]], "targetBreakbarDamage1S": [[[0, 0, 300, 300]]],
			"buffUptimes": [
				{"id": 740, "buffData": [{"uptime": 6, "presence": 80}], "states": [[-10, 0], [500, 10], [2000, 0]], "statesPerSource": {"A": [[500, 10], [2000, 0]]}},
				{"id": 5, "buffData": [{"uptime": 100}]}],
			"selfBuffs": [{"id": 740, "buffData": [{"generation": 6}]}],
			"groupBuffs": [{"id": 1187, "buffData": [{"generation": 40}]}],
			"squadBuffs": [{"id": 1187, "buffData": [{"generation": 60}]}],
			"combatReplayData": {"start": 0, "end": 2500, "positions": [[10, 20]], "down": [[1000, 1500]], "dead": []}},
		{"account": "b.2", "name": "B", "group": 1,
			"buffUptimes": [{"id": 1187, "buffData": [{"uptime": 40}], "states": [[0, 1], [1000, 0]], "statesPerSource": {"A": [[0, 1], [1000, 0]]}}]},
		{"account": "c.3", "name": "C", "group": 2,
			"buffUptimes": [{"id": 1187, "buffData": [{"uptime": 80}], "states": [[0, 0], [500, 1]], "statesPerSource": {"A": [[500, 1]]}}]}]
}`

func TestDetailler(t *testing.T) {
	b := &banc{T: t}
	d, err := detailler([]byte(detailsFictifs))
	if err != nil {
		t.Fatal(err)
	}
	b.attendu("tranches", fmt.Sprint(d.DureeMS, d.PasMS, len(d.Players)), "2500 1000 3")
	a := d.Players[0]
	b.attendu("cibles par nom, boss d'abord", d.Cibles, "[{Boss 1 true false} {Second boss 1 true false} {Garde 2 false false} { 0 false true}]")
	lire := func(l []*Quantite) (s []Quantite) {
		for _, q := range l {
			if q == nil {
				q = &Quantite{}
			}
			s = append(s, *q)
		}
		return
	}
	b.attendu("dégâts par cible, premiers coups compris", lire(a.Degats), "[{600 [20 280 300]} {100 [0 100 0]} {350 [100 50 200]} {150 [0 0 150]}]")
	b.attendu("défiance", fmt.Sprint(d.Defiance, lire(a.Defiance)), "true [{300 [0 300 0]} {0 []} {0 []} {50.5 [0 50.5 0]}]")
	b.attendu("dégâts absents", lire(d.Players[1].Degats), "[{0 []} {0 []} {0 []} {0 []}]")

	parID := map[int]Boon{}
	for _, x := range d.Boons {
		parID[x.ID] = x
	}
	b.attendu("boons présents seulement", len(parID), 2)
	pouvoir, celerite := parID[740], parID[1187]
	b.attendu("cumulable", fmt.Sprint(pouvoir.Cumulable, celerite.Cumulable), "true false")
	b.attendu("cumuls reçus", *pouvoir.Recus[0], "{6 80 [5 10 0]}")
	b.attendu("jamais reçu", pouvoir.Recus[1] == nil, true)
	b.attendu("cumuls donnés à soi", *pouvoir.Donnes[0].Soi, "{6 0 [5 10 0]}")
	b.attendu("durée reçue", *celerite.Recus[2], "{80 0 [50 100 100]}")
	b.attendu("durée donnée au groupe", *celerite.Donnes[0].Subgroup, "{40 0 [100 0 0]}")
	b.attendu("durée donnée à l'escouade", *celerite.Donnes[0].Escouade, "{60 0 [75 50 50]}")
	b.attendu("rien donné", celerite.Donnes[1].Escouade == nil, true)

	r := d.Replay
	b.attendu("acteurs", len(r.Acteurs), 3)
	b.attendu("boss", fmt.Sprint(r.Acteurs[0].Principal, r.Acteurs[0].Positions, r.Acteurs[0].Mort, r.Acteurs[0].Absent, r.Acteurs[0].Vie),
		"true [1.3 2 3 4] [[2400 2500]] [] [[0 100] [2000 40.5]]")
	b.attendu("première position au pas suivant", r.Acteurs[1].DebutMS, 600)
	b.attendu("mécaniques propres au combat, là où quelqu'un est", r.Mecaniques, "[{Kick Coup [[100 2] [700 1]]}]")
	b.attendu("joueur à terre", fmt.Sprint(*r.Acteurs[2].Player, r.Acteurs[2].ATerre), "0 [[1000 1500]]")
}

func TestDetaillerIncomplet(t *testing.T) {
	b := &banc{T: t}
	d, err := detailler([]byte(combatEI(7, true, "", 5000, "a.1")))
	b.attendu("ni boons, ni replay", fmt.Sprint(err, len(d.Players), len(d.Boons), d.Replay == nil, d.Defiance), "<nil> 1 0 true false")
	b.attendu("cibles sans reste", d.Cibles, "[{A 1 true false} {B 1 true false} {Sbire 1 false false}]")

	// Des cibles qui dépassent le total : aucun reste n'est inventé.
	r := repartir(Quantite{100, []float64{10, 90}}, []Quantite{{80, []float64{20, 60}}}, []int{0}, 2)
	b.attendu("données contradictoires", r[1] == nil, true)
	r = repartir(Quantite{Total: 100}, []Quantite{{80, []float64{20, 60}}}, []int{0}, 2)
	b.attendu("total sans évolution", *r[1], "{20 []}")
	for _, brut := range []string{`{}`, `{"durationMS": 0}`, `[`} {
		if _, err := detailler([]byte(brut)); err == nil {
			t.Error("accepté : ", brut)
		}
	}
	for duree, pas := range map[int64]int64{1: 1000, 300_000: 1000, 300_001: 2000, 600_000: 2000, 600_001: 3000, 18_000_000: 60_000, 18_000_001: 120_000} {
		b.attendu(fmt.Sprint("pas pour ", duree), pasDeTranche(duree), pas)
	}
	// Des états hors du combat, ou une dernière tranche courte, ne débordent pas.
	x := make([]float64, 3)
	ajouterMoyennes(x, etatsEI{{-5000, 1}, {900, 0}, {2500, 1}, {99999, 0}}, 1000, 2600, 1)
	b.attendu("tranches bornées", fmt.Sprintf("%.3f", x), "[0.900 0.000 0.167]")
}

// Sur de vraies conversions, hors dépôt : la moyenne des tranches redonne les totaux d'EI.
//
//	DETAILS_JSON='<dossier>/*.json.gz'
func TestDetailsReels(t *testing.T) {
	fichiers, _ := filepath.Glob(os.Getenv("DETAILS_JSON"))
	if len(fichiers) == 0 {
		t.Skip("DETAILS_JSON n'est pas réglé")
	}
	for i, f := range fichiers {
		brut, err := lireGzip(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := detailler(brut)
		if err != nil {
			t.Fatal(err)
		}
		mesures, pire := 0, 0.0
		verifier := func(valeur float64, e []float64) {
			somme := 0.0
			for k, v := range e {
				somme += v * float64(min(d.PasMS, d.DureeMS-int64(k)*d.PasMS))
			}
			mesures++
			pire = max(pire, abs(somme/float64(d.DureeMS)-valeur))
		}
		for _, x := range d.Boons {
			for k := range d.Players {
				for _, m := range []*Mesure{x.Recus[k], x.Donnes[k].Soi, x.Donnes[k].Subgroup, x.Donnes[k].Escouade} {
					if m != nil {
						verifier(m.Valeur, m.Evolution)
					}
				}
			}
		}
		if pire > 0.1 {
			t.Errorf("fichier %d : écart de %.3f sur un boon", i+1, pire)
		}
		// Total, puis chaque cible du JSON : rien ne se perd dans les groupes.
		var e detailsEI
		json.Unmarshal(brut, &e)
		k, quantites := 0, 0
		for _, j := range e.Players {
			if j.IsFake || j.FriendlyNPC {
				continue
			}
			for _, x := range []struct {
				nom   string
				l     []*Quantite
				total float64
				un    func(c int) float64
			}{
				{"dégâts", d.Players[k].Degats, j.DpsAll[0].Damage, func(c int) float64 { return j.DpsTargets[c][0].Damage }},
				{"défiance", d.Players[k].Defiance, valeurOuZero(j.DpsAll[0].Defiance), func(c int) float64 { return valeurOuZero(j.DpsTargets[c][0].Defiance) }},
			} {
				attendu, somme := map[string]float64{}, 0.0
				for c, t := range e.Targets {
					if !t.IsFake {
						attendu[rangEI.ReplaceAllString(t.Name, "")] += x.un(c)
					}
				}
				for g, q := range x.l {
					if q == nil {
						q = &Quantite{Evolution: []float64{0}}
					}
					quantites++
					somme += q.Total
					evolution := 0.0
					for _, v := range q.Evolution {
						evolution += v
					}
					if abs(evolution-q.Total) > 0.5 || !d.Cibles[g].Autres && abs(attendu[d.Cibles[g].Nom]-q.Total) > 0.5 {
						t.Errorf("fichier %d : %s, joueur %d, cible %d : %v", i+1, x.nom, k, g, q.Total)
					}
				}
				if abs(somme-x.total) > 0.5 {
					t.Errorf("fichier %d : %s, joueur %d : %v au lieu de %v", i+1, x.nom, k, somme, x.total)
				}
			}
			k++
		}
		leger, _ := json.Marshal(d)
		t.Logf("fichier %d : %d mesures de boons, écart %.3f ; %d quantités par cible ; pas %d ms ; %d Ko au lieu de %d", i+1, mesures, pire, quantites, d.PasMS, len(leger)/1024, len(brut)/1024)
	}
}

func valeurOuZero(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func abs(v float64) float64 { return max(v, -v) }

func TestRouteDetails(t *testing.T) {
	b := monter(t, nil)
	b.envoyer(combatEI(7, true, "2026-01-02 20:00:00 +00:00", 5000, "a.1", "b.2"))
	b.vider()
	code, v := b.appel("GET", "/api/fights/1/details", b.jeton, nil)
	b.attendu("détails sans boons ni replay", fmt.Sprint(code, len(v["players"].([]any)), v["boons"], v["replay"]), "200 2 [] <nil>")
	code, v = b.appel("GET", "/api/fights/9/details", b.jeton, nil)
	b.attendu("combat inconnu", fmt.Sprint(code, v["code"]), "404fight_not_found")

	r := httptest.NewRequest("GET", "/api/fights/1/details", nil)
	r.Header.Set("Authorization", "Bearer "+b.jeton)
	r.Header.Set("Accept-Encoding", "gzip, br")
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	z, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	var d Details
	b.attendu("réponse compressée", fmt.Sprint(json.NewDecoder(z).Decode(&d), w.Header().Get("Content-Encoding"), d.DureeMS), "<nil>gzip5000")

	fichiers, _ := filepath.Glob(b.base.absolutePath("json/*/*.gz"))
	for _, f := range fichiers {
		os.Remove(f)
	}
	code, v = b.appel("GET", "/api/fights/1/details", b.jeton, nil)
	b.attendu("JSON perdu", fmt.Sprint(code, v["code"]), "404details_unavailable")
}
