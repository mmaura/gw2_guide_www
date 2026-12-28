package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Cible principale d'un combat. Les combats à plusieurs boss en ont plusieurs.
type Cible struct {
	ID          int     `json:"id"`
	Nom         string  `json:"name"`
	VieRestante float64 `json:"health_left"`
}

type Player struct {
	AccountName    string `json:"account_name,omitempty"` // absent for a visitor, see seenBy
	CharacterName  string `json:"character_name"`
	Specialization string `json:"specialization"`
	Subgroup       int    `json:"subgroup"`
}

// seenBy returns the player as this reader may see them. Only a session opened
// with a password sees account names: neither a visitor nor a device does.
// Every public answer that holds players goes through here.
func (j Player) seenBy(reader Token) Player {
	if !reader.isSiteSession() {
		j.AccountName = ""
	}
	return j
}

// Resume est ce que la base retient d'un combat.
type Resume struct {
	BossID       int
	BossNom      string
	Down         bool
	CM           bool
	CMLegendaire bool
	Echelle      int
	Debut        time.Time
	DureeMS      int64
	VieRestante  *float64
	Cibles       []Cible
	Players      []Player
	Portees      map[string]string // guilde représentée par chaque compte, brute
	VersionEI    string
}

// Comptes identifie le groupe, quel que soit l'ordre des joueurs dans le log.
func (r Resume) Comptes() string {
	var c []string
	for _, j := range r.Players {
		c = append(c, j.AccountName)
	}
	sort.Strings(c)
	return strings.Join(c, "\n")
}

type jsonEI struct {
	Version       string `json:"eliteInsightsVersion"`
	TriggerID     int    `json:"triggerID"`
	Name          string `json:"name"`
	FightName     string `json:"fightName"`
	Success       bool   `json:"success"`
	IsCM          bool   `json:"isCM"`
	IsLegendaryCM bool   `json:"isLegendaryCM"`
	FractalScale  int    `json:"fractalScale"`
	DurationMS    int64  `json:"durationMS"`
	TimeStartStd  string `json:"timeStartStd"`
	Targets       []struct {
		ID     int     `json:"id"`
		Name   string  `json:"name"`
		IsFake bool    `json:"isFake"`
		Burned float64 `json:"healthPercentBurned"`
	} `json:"targets"`
	Players []struct {
		Account     string `json:"account"`
		Name        string `json:"name"`
		Profession  string `json:"profession"`
		Group       int    `json:"group"`
		GuildID     string `json:"guildID"` // au format de l'API de Guild Wars 2, ou absent
		IsFake      bool   `json:"isFake"`
		FriendlyNPC bool   `json:"friendlyNPC"`
	} `json:"players"`
	Phases []struct {
		TargetPriorities map[int]string `json:"targetPriorities"`
	} `json:"phases"`
}

// ciblesPrincipales dit si la cible de rang i est un boss du combat. La première
// phase couvre tout le combat et désigne les cibles principales. À défaut, on
// prend celles qui portent l'identifiant du boss.
func ciblesPrincipales(boss int, ids []int, priorites map[int]string) func(i int) bool {
	for i, p := range priorites {
		if p == "MAIN" && i >= 0 && i < len(ids) {
			return func(i int) bool { return priorites[i] == "MAIN" }
		}
	}
	return func(i int) bool { return ids[i] == boss }
}

// resumer extrait le résumé du JSON d'Elite Insights et rend ce JSON sans
// l'adresse de l'instance de jeu, qui n'est gardée nulle part.
func resumer(brut []byte) (Resume, []byte, error) {
	var e jsonEI
	var r Resume
	if err := json.Unmarshal(brut, &e); err != nil {
		return r, nil, fmt.Errorf("JSON d'Elite Insights illisible : %w", err)
	}
	debut, err := time.Parse("2006-01-02 15:04:05 -07:00", e.TimeStartStd)
	if err != nil {
		return r, nil, errors.New("date du combat illisible")
	}
	if e.TriggerID == 0 {
		return r, nil, errors.New("boss absent du JSON")
	}
	r = Resume{
		BossID: e.TriggerID, BossNom: e.FightName, Down: e.Success,
		CM: e.IsCM, CMLegendaire: e.IsLegendaryCM, Echelle: e.FractalScale,
		Debut: debut.UTC(), DureeMS: e.DurationMS, VersionEI: e.Version,
		Cibles: []Cible{}, Portees: map[string]string{},
	}
	if r.BossNom == "" {
		r.BossNom = e.Name
	}

	ids := make([]int, len(e.Targets))
	for i, c := range e.Targets {
		ids[i] = c.ID
	}
	var priorites map[int]string
	if len(e.Phases) > 0 {
		priorites = e.Phases[0].TargetPriorities
	}
	principale := ciblesPrincipales(e.TriggerID, ids, priorites)
	somme := 0.0
	for i, c := range e.Targets {
		if c.IsFake || !principale(i) {
			continue
		}
		reste := math.Round(min(100, max(0, 100-c.Burned))*100) / 100
		r.Cibles = append(r.Cibles, Cible{c.ID, c.Name, reste})
		somme += reste
	}
	// Certains boss sont vaincus avant 0 % : un down n'a pas de vie restante.
	if r.Down {
		r.VieRestante = new(float64)
	} else if n := len(r.Cibles); n > 0 {
		moyenne := math.Round(somme/float64(n)*100) / 100
		r.VieRestante = &moyenne
	}

	for _, j := range e.Players {
		if !j.IsFake && !j.FriendlyNPC {
			r.Players = append(r.Players, Player{j.Account, j.Name, j.Profession, j.Group})
			if r.Portees[j.Account] == "" { // un compte peut y être avec deux personnages
				r.Portees[j.Account] = j.GuildID
			}
		}
	}
	if len(r.Players) == 0 {
		return r, nil, errors.New("aucun joueur dans le JSON")
	}

	var champs map[string]json.RawMessage
	if err := json.Unmarshal(brut, &champs); err != nil {
		return r, nil, err
	}
	delete(champs, "instanceIP")
	propre, err := json.Marshal(champs)
	return r, propre, err
}
