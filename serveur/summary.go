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

// Target is a main target of a fight. Fights with several bosses have several.
type Target struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	HealthLeft float64 `json:"health_left"`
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

// Summary is what the database keeps of a fight.
type Summary struct {
	BossID       int
	BossName     string
	Down         bool
	CM           bool
	LegendaryCM  bool
	FractalScale int
	Start        time.Time
	DurationMS   int64
	HealthLeft   *float64
	Targets      []Target
	Players      []Player
	Represented  map[string]string // guild represented by each account, raw
	EIVersion    string
}

// AccountNames identifies the group, whatever the order of the players in the log.
func (r Summary) AccountNames() string {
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
		GuildID     string `json:"guildID"` // in the format of the Guild Wars 2 API, or absent
		IsFake      bool   `json:"isFake"`
		FriendlyNPC bool   `json:"friendlyNPC"`
	} `json:"players"`
	Phases []struct {
		TargetPriorities map[int]string `json:"targetPriorities"`
	} `json:"phases"`
}

// mainTargets tells whether the target of rank i is a boss of the fight. The
// first phase covers the whole fight and names the main targets. Failing that,
// those with the identifier of the boss are taken.
func mainTargets(boss int, ids []int, priorities map[int]string) func(i int) bool {
	for i, p := range priorities {
		if p == "MAIN" && i >= 0 && i < len(ids) {
			return func(i int) bool { return priorities[i] == "MAIN" }
		}
	}
	return func(i int) bool { return ids[i] == boss }
}

// summarize extracts the summary from the Elite Insights JSON and returns this
// JSON without the address of the game instance, which is kept nowhere.
func summarize(raw []byte) (Summary, []byte, error) {
	var e jsonEI
	var r Summary
	if err := json.Unmarshal(raw, &e); err != nil {
		return r, nil, fmt.Errorf("unreadable Elite Insights JSON: %w", err)
	}
	start, err := time.Parse("2006-01-02 15:04:05 -07:00", e.TimeStartStd)
	if err != nil {
		return r, nil, errors.New("unreadable fight date")
	}
	if e.TriggerID == 0 {
		return r, nil, errors.New("boss missing from the JSON")
	}
	r = Summary{
		BossID: e.TriggerID, BossName: e.FightName, Down: e.Success,
		CM: e.IsCM, LegendaryCM: e.IsLegendaryCM, FractalScale: e.FractalScale,
		Start: start.UTC(), DurationMS: e.DurationMS, EIVersion: e.Version,
		Targets: []Target{}, Represented: map[string]string{},
	}
	if r.BossName == "" {
		r.BossName = e.Name
	}

	ids := make([]int, len(e.Targets))
	for i, c := range e.Targets {
		ids[i] = c.ID
	}
	var priorities map[int]string
	if len(e.Phases) > 0 {
		priorities = e.Phases[0].TargetPriorities
	}
	isMain := mainTargets(e.TriggerID, ids, priorities)
	sum := 0.0
	for i, c := range e.Targets {
		if c.IsFake || !isMain(i) {
			continue
		}
		rest := math.Round(min(100, max(0, 100-c.Burned))*100) / 100
		r.Targets = append(r.Targets, Target{c.ID, c.Name, rest})
		sum += rest
	}
	// Some bosses are beaten before 0 %: a down has no health left.
	if r.Down {
		r.HealthLeft = new(float64)
	} else if n := len(r.Targets); n > 0 {
		average := math.Round(sum/float64(n)*100) / 100
		r.HealthLeft = &average
	}

	for _, j := range e.Players {
		if !j.IsFake && !j.FriendlyNPC {
			r.Players = append(r.Players, Player{j.Account, j.Name, j.Profession, j.Group})
			if r.Represented[j.Account] == "" { // an account may be there with two characters
				r.Represented[j.Account] = j.GuildID
			}
		}
	}
	if len(r.Players) == 0 {
		return r, nil, errors.New("no player in the JSON")
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return r, nil, err
	}
	delete(fields, "instanceIP")
	clean, err := json.Marshal(fields)
	return r, clean, err
}
