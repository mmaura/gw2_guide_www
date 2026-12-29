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

// Details of a fight for the History page: damage, boons and positions, taken
// from the Elite Insights JSON kept on disk, much lighter.
// Anything that may be missing in this JSON is null or empty, never an error.

// maxSteps bounds the histograms: 2 s per step for a 10 minute fight. The site
// groups steps if the screen is narrow.
const maxSteps = 300

type Details struct {
	DurationMS int64           `json:"duration_ms"`
	StepMS     int64           `json:"step_ms"` // duration of a step; the last one may be shorter
	Targets    []TargetGroup   `json:"targets"`
	Defiance   bool            `json:"defiance"` // false if Elite Insights says nothing about it
	Players    []PlayerDetails `json:"players"`
	Boons      []Boon          `json:"boons"`
	Replay     *Replay         `json:"replay"`
}

// TargetGroup gathers the enemies of the same name, in the language of the log.
type TargetGroup struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Main  bool   `json:"main"`
	// What Elite Insights counts in the total without saying on which enemy.
	Other bool `json:"other"`
}

type PlayerDetails struct {
	Player
	Damage   []*Quantity `json:"damage"`   // in the order of the targets, null if nothing
	Defiance []*Quantity `json:"defiance"` // likewise
}

type Quantity struct {
	Total    float64   `json:"total"`
	Timeline []float64 `json:"timeline"` // quantity of each step; null if unknown
}

// Metric of a boon: average stacks if it is stackable, otherwise % of the time.
type Metric struct {
	Value    float64   `json:"value"`
	Presence float64   `json:"presence,omitempty"` // stackable: % of the time with at least one stack
	Timeline []float64 `json:"timeline"`
}

// Given by a player. Subgroup and squad are averages per other player, without them.
type Given struct {
	Self     *Metric `json:"self"`
	Subgroup *Metric `json:"subgroup"`
	Squad    *Metric `json:"squad"`
}

type Boon struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"` // in English
	Stackable bool      `json:"stackable"`
	Received  []*Metric `json:"received"` // in the order of the players
	Given     []Given   `json:"given"`
}

// Replay: positions in pixels of the Elite Insights map, y downwards.
type Replay struct {
	Width         float64    `json:"width"`
	Height        float64    `json:"height"`
	PixelsPerUnit float64    `json:"pixels_per_unit"` // distance unit of the game
	StepMS        int64      `json:"step_ms"`
	Actors        []Actor    `json:"actors"`
	Mechanics     []Mechanic `json:"mechanics"`
}

// Mechanic specific to the fight. Elite Insights does not give its place, only
// who it hits: it is shown at the position of that actor.
type Mechanic struct {
	Name        string     `json:"name"` // in English, like the description
	Description string     `json:"description"`
	Events      [][2]int64 `json:"events"` // instant, rank of the actor
}

// commonMechanics: first byte of the identifier Elite Insights gives to the
// mechanics of all fights (downed, knocked back, boon maybe missed…).
const commonMechanics = 0x01

type Actor struct {
	Player    *int         `json:"player"` // rank in players, null for an enemy
	Name      string       `json:"name"`
	Main      bool         `json:"main"`
	StartMS   int64        `json:"start_ms"` // instant of the first position
	EndMS     int64        `json:"end_ms"`
	Positions []float64    `json:"positions"` // x, y, x, y…
	Downed    [][2]int64   `json:"downed"`
	Dead      [][2]int64   `json:"dead"`
	Absent    [][2]int64   `json:"absent"`
	Health    [][2]float64 `json:"health"` // instant, %; main targets only
}

type statesEI [][2]float64 // instant in ms, value held until the next one

type buffsEI []struct {
	ID       int `json:"id"`
	BuffData []struct {
		Uptime     float64 `json:"uptime"`
		Presence   float64 `json:"presence"`
		Generation float64 `json:"generation"`
	} `json:"buffData"`
	States   statesEI            `json:"states"`
	BySource map[string]statesEI `json:"statesPerSource"` // by character name
}

type replayEI struct {
	Start     int64        `json:"start"`
	End       int64        `json:"end"`
	Positions [][2]float64 `json:"positions"`
	Dead      [][2]int64   `json:"dead"`
	Down      [][2]int64   `json:"down"`
	DC        [][2]int64   `json:"dc"`
}

type damageEI []struct {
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
		Health [][2]float64 `json:"healthPercents"`
		Replay *replayEI    `json:"combatReplayData"`
	} `json:"targets"`
	Players []struct {
		Account          string        `json:"account"`
		Name             string        `json:"name"`
		Profession       string        `json:"profession"`
		Group            int           `json:"group"`
		IsFake           bool          `json:"isFake"`
		FriendlyNPC      bool          `json:"friendlyNPC"`
		DpsAll           damageEI      `json:"dpsAll"`         // per phase
		DpsTargets       []damageEI    `json:"dpsTargets"`     // per target, then per phase
		Damage1S         [][]float64   `json:"damage1S"`       // per phase, running total at each second
		TargetDamage1S   [][][]float64 `json:"targetDamage1S"` // per target, then per phase
		Defiance1S       [][]float64   `json:"breakbarDamage1S"`
		TargetDefiance1S [][][]float64 `json:"targetBreakbarDamage1S"`
		Received         buffsEI       `json:"buffUptimes"`      // the first entry of buffData covers the whole fight
		Self             buffsEI       `json:"selfBuffs"`        //
		Subgroup         buffsEI       `json:"groupBuffs"`       // without the player
		Squad            buffsEI       `json:"squadBuffs"`       // without the player
		Replay           *replayEI     `json:"combatReplayData"` //
	} `json:"players"`
}

func (b buffsEI) value(id int) (uptime, presence, generation float64, found bool) {
	for _, x := range b {
		if x.ID == id && len(x.BuffData) > 0 {
			d := x.BuffData[0]
			return d.Uptime, d.Presence, d.Generation, true
		}
	}
	return
}

func roundTo(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}

// stepFor is the smallest "round" duration giving at most maxSteps steps.
func stepFor(duration int64) int64 {
	for _, s := range []int64{1, 2, 3, 5, 10, 15, 20, 30, 60} {
		if duration <= s*1000*maxSteps {
			return s * 1000
		}
	}
	return (duration/(60000*maxSteps) + 1) * 60000
}

// addAverages adds to each step the average value of the state, times weight.
func addAverages(steps []float64, e statesEI, step, duration int64, weight float64) {
	for i, x := range e {
		start, end := max(0, x[0]), float64(duration)
		if i+1 < len(e) {
			end = min(end, e[i+1][0])
		}
		for start < end && x[1] != 0 {
			k := int(start) / int(step)
			edge := min(float64(int64(k+1)*step), float64(duration))
			steps[k] += x[1] * weight * (min(end, edge) - start) / (edge - float64(int64(k)*step))
			start = edge
		}
	}
}

// perStep differentiates a running total, given at each second then at the end of the fight.
func perStep(cumulative []float64, step, duration int64, n int) []float64 {
	if len(cumulative) < 2 {
		return nil
	}
	t := make([]float64, n)
	before := 0.0 // and not cumulative[0]: the first hits are already in it
	for i := range t {
		end := min(int64(i+1)*step, duration)
		c := cumulative[min(int((end+999)/1000), len(cumulative)-1)]
		t[i] = roundTo(c-before, 1)
		before = c
	}
	return t
}

func (q *Quantity) add(x Quantity, sign float64) {
	q.Total = roundTo(q.Total+sign*x.Total, 1)
	if q.Timeline == nil || x.Timeline == nil {
		q.Timeline = nil
		return
	}
	for i := range q.Timeline {
		q.Timeline[i] = roundTo(q.Timeline[i]+sign*x.Timeline[i], 1)
	}
}

// distribute sums the quantities per target group. The last group receives the
// rest of the total, unless the Elite Insights data contradict each other.
func distribute(total Quantity, targets []Quantity, group []int, count int) []*Quantity {
	r := make([]*Quantity, count)
	rest := Quantity{total.Total, slices.Clone(total.Timeline)}
	for c, q := range targets {
		g := group[c]
		if g < 0 || q.Total == 0 {
			continue
		}
		if r[g] == nil {
			r[g] = &Quantity{Timeline: make([]float64, len(q.Timeline))}
		}
		r[g].add(q, 1)
		rest.add(q, -1)
	}
	if rest.Total > 0 && (rest.Timeline == nil || slices.Min(rest.Timeline) >= 0) {
		r[count-1] = &rest
	}
	return r
}

// Elite Insights adds to enemies of the same name their place ("NW") and their rank.
var rankEI = regexp.MustCompile(`( (N|S|E|W|NE|NW|SE|SW))?( \d+)?$`)

// intervals bounds to the fight those of EI, some of which start or end "at infinity".
func intervals(l [][2]int64, duration int64) [][2]int64 {
	r := [][2]int64{}
	for _, x := range l {
		if a, b := max(0, x[0]), min(duration, x[1]); b > a {
			r = append(r, [2]int64{a, b})
		}
	}
	return r
}

func buildDetails(raw []byte) (*Details, error) {
	var e detailsEI
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	duration := e.DurationMS
	if duration <= 0 {
		return nil, errors.New("fight duration missing")
	}
	step := stepFor(duration)
	n := int((duration + step - 1) / step)
	d := &Details{DurationMS: duration, StepMS: step, Targets: []TargetGroup{}, Players: []PlayerDetails{}, Boons: []Boon{}}

	ids := make([]int, len(e.Targets))
	for i, t := range e.Targets {
		ids[i] = t.ID
	}
	var priorities map[int]string
	if len(e.Phases) > 0 {
		priorities = e.Phases[0].TargetPriorities
	}
	isMain := mainTargets(e.TriggerID, ids, priorities)

	players := e.Players[:0]
	for _, j := range e.Players {
		if !j.IsFake && !j.FriendlyNPC {
			players = append(players, j)
		}
	}
	group := make([]int, len(e.Targets))           // -1: fake target, counted with the rest
	for _, mainPass := range []bool{true, false} { // bosses first
		for i, t := range e.Targets {
			if t.IsFake {
				group[i] = -1
			} else if isMain(i) == mainPass {
				name := t.Name
				if short := rankEI.ReplaceAllString(name, ""); short != "" {
					name = short
				}
				g := slices.IndexFunc(d.Targets, func(c TargetGroup) bool { return c.Name == name && c.Main == mainPass })
				if g < 0 {
					g = len(d.Targets)
					d.Targets = append(d.Targets, TargetGroup{Name: name, Main: mainPass})
				}
				d.Targets[g].Count++
				group[i] = g
			}
		}
	}
	d.Targets = append(d.Targets, TargetGroup{Other: true})
	for _, j := range players {
		var damage, defiance Quantity
		if len(j.DpsAll) > 0 {
			damage.Total = j.DpsAll[0].Damage
			if v := j.DpsAll[0].Defiance; v != nil {
				defiance.Total, d.Defiance = *v, true
			}
		}
		if len(j.Damage1S) > 0 {
			damage.Timeline = perStep(j.Damage1S[0], step, duration, n)
		}
		if len(j.Defiance1S) > 0 {
			defiance.Timeline = perStep(j.Defiance1S[0], step, duration, n)
		}
		damageBy, defianceBy := make([]Quantity, len(e.Targets)), make([]Quantity, len(e.Targets))
		for c := range e.Targets {
			if c < len(j.DpsTargets) && len(j.DpsTargets[c]) > 0 {
				damageBy[c].Total = j.DpsTargets[c][0].Damage
				if v := j.DpsTargets[c][0].Defiance; v != nil {
					defianceBy[c].Total = *v
				}
			}
			if c < len(j.TargetDamage1S) && len(j.TargetDamage1S[c]) > 0 {
				damageBy[c].Timeline = perStep(j.TargetDamage1S[c][0], step, duration, n)
			}
			if c < len(j.TargetDefiance1S) && len(j.TargetDefiance1S[c]) > 0 {
				defianceBy[c].Timeline = perStep(j.TargetDefiance1S[c][0], step, duration, n)
			}
		}
		d.Players = append(d.Players, PlayerDetails{
			Player:   Player{j.Account, j.Name, j.Profession, j.Group},
			Damage:   distribute(damage, damageBy, group, len(d.Targets)),
			Defiance: distribute(defiance, defianceBy, group, len(d.Targets)),
		})
	}
	// Without a rest, no "others" entry.
	if last := len(d.Targets) - 1; !slices.ContainsFunc(d.Players, func(j PlayerDetails) bool {
		return j.Damage[last] != nil || j.Defiance[last] != nil
	}) {
		d.Targets = d.Targets[:last]
		for i := range d.Players {
			d.Players[i].Damage, d.Players[i].Defiance = d.Players[i].Damage[:last], d.Players[i].Defiance[:last]
		}
	}

	// One map per player avoids going through their buffs again for each given boon.
	states := make([]map[int]int, len(players))
	seen := map[int]bool{}
	for i, j := range players {
		states[i] = map[int]int{}
		for k, b := range j.Received {
			states[i][b.ID] = k
			seen[b.ID] = true
		}
	}
	for key, info := range e.BuffMap {
		id, err := strconv.Atoi(strings.TrimPrefix(key, "b"))
		if err != nil || info.Classification != "Boon" || !seen[id] {
			continue
		}
		b := Boon{ID: id, Name: info.Name, Stackable: info.Stacking}
		scale, decimals := 100.0, 1
		if b.Stackable {
			scale, decimals = 1, 2
		}
		metric := func(value, presence float64, add func([]float64) bool) *Metric {
			m := &Metric{Value: value, Presence: presence}
			t := make([]float64, n)
			if add(t) {
				for i := range t {
					t[i] = roundTo(t[i], decimals)
				}
				m.Timeline = t
			}
			return m
		}
		for i, j := range players {
			// Received
			if k, ok := states[i][id]; ok {
				uptime, presence, _, _ := j.Received.value(id)
				b.Received = append(b.Received, metric(uptime, presence, func(t []float64) bool {
					addAverages(t, j.Received[k].States, step, duration, scale)
					return len(j.Received[k].States) > 0
				}))
			} else {
				b.Received = append(b.Received, nil)
			}
			// Given: what each receiver holds from this player.
			given := func(total buffsEI, allowed func(r int) bool) *Metric {
				_, _, generation, ok := total.value(id)
				if !ok {
					return nil
				}
				return metric(generation, 0, func(t []float64) (found bool) {
					count := 0
					for r := range players {
						if allowed(r) {
							count++
						}
					}
					for r := range players {
						if k, ok := states[r][id]; ok && allowed(r) {
							s := players[r].Received[k].BySource
							found = found || s != nil
							addAverages(t, s[j.Name], step, duration, scale/float64(count))
						}
					}
					return
				})
			}
			b.Given = append(b.Given, Given{
				Self:     given(j.Self, func(r int) bool { return r == i }),
				Subgroup: given(j.Subgroup, func(r int) bool { return r != i && players[r].Group == j.Group }),
				Squad:    given(j.Squad, func(r int) bool { return r != i }),
			})
		}
		d.Boons = append(d.Boons, b)
	}

	if m := e.Meta; m != nil && m.PollingRate > 0 && m.InchToPixel > 0 && len(m.Sizes) == 2 && m.Sizes[0] > 0 && m.Sizes[1] > 0 {
		r := &Replay{Width: m.Sizes[0], Height: m.Sizes[1], PixelsPerUnit: m.InchToPixel, StepMS: m.PollingRate, Actors: []Actor{}}
		actor := func(c *replayEI, name string) {
			if c == nil || len(c.Positions) == 0 {
				return
			}
			a := Actor{Name: name, EndMS: min(duration, c.End),
				// EI records positions at the multiples of the step between start and end.
				StartMS: (max(0, c.Start) + r.StepMS - 1) / r.StepMS * r.StepMS,
				Downed:  intervals(c.Down, duration), Dead: intervals(c.Dead, duration), Absent: intervals(c.DC, duration)}
			for _, p := range c.Positions {
				a.Positions = append(a.Positions, roundTo(p[0], 1), roundTo(p[1], 1))
			}
			r.Actors = append(r.Actors, a)
		}
		for i, t := range e.Targets {
			before := len(r.Actors)
			if !t.IsFake {
				actor(t.Replay, t.Name)
			}
			if len(r.Actors) > before && isMain(i) {
				r.Actors[before].Main, r.Actors[before].Health = true, t.Health
			}
		}
		positions := false
		for i, j := range players {
			before := len(r.Actors)
			actor(j.Replay, j.Name)
			if len(r.Actors) > before {
				r.Actors[before].Player, positions = &i, true
			}
		}
		if positions {
			r.Mechanics = []Mechanic{}
			for _, m := range e.Mechanics {
				if m.ID>>24 == commonMechanics {
					continue
				}
				x := Mechanic{Name: m.FullName, Description: m.Description}
				for _, v := range m.Data {
					// The only actor of this name present at this instant; otherwise the place is unknown.
					found, count := 0, 0
					for i, a := range r.Actors {
						if a.Name == v.Actor && v.Time >= a.StartMS && v.Time <= a.EndMS {
							found, count = i, count+1
						}
					}
					if count == 1 && v.Time <= duration {
						x.Events = append(x.Events, [2]int64{v.Time, int64(found)})
					}
				}
				if len(x.Events) > 0 {
					r.Mechanics = append(r.Mechanics, x)
				}
			}
			d.Replay = r
		}
	}
	return d, nil
}

var (
	errFight   = refusal{http.StatusNotFound, "fight_not_found", "unknown fight"}
	errDetails = refusal{http.StatusNotFound, "details_unavailable", "the details of this fight are not available"}
)

// readableFight returns a fight. All of them are public, with or without a guild.
func (a *API) readableFight(ctx context.Context, id int64) (Fight, error) {
	c, err := readFight(a.db.QueryRow(ctx, "SELECT "+fightColumns+" FROM fights WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		err = errFight
	}
	return c, err
}

func (a *API) details(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := a.readableFight(ctx, pathID(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var path *string
	if err := a.db.QueryRow(ctx, "SELECT l.json_path FROM fights c JOIN logs l ON l.id = c.log_id WHERE c.id = $1", c.ID).
		Scan(&path); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.internalError(w, r, err)
		return
	}
	if path == nil || *path == "" {
		a.fail(w, r, errDetails)
		return
	}
	d, err := a.readDetails(ctx, *path)
	if errors.Is(err, fs.ErrNotExist) {
		err = errDetails
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	for i := range d.Players {
		d.Players[i].Player = d.Players[i].seenBy(tokenFrom(r))
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		writeJSON(w, http.StatusOK, d)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(w)
	json.NewEncoder(z).Encode(d)
	z.Close()
}

// readDetails: a decompressed raid JSON takes a lot of memory, so one at a time.
func (a *API) readDetails(ctx context.Context, path string) (*Details, error) {
	select {
	case a.readings <- struct{}{}:
		defer func() { <-a.readings }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	raw, err := readGzip(a.db.absolutePath(path))
	if err != nil {
		return nil, err
	}
	return buildDetails(raw)
}

func readGzip(path string) ([]byte, error) {
	f, err := os.Open(path)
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
