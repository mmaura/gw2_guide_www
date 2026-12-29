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

// A made-up fight of 2.5 s, one-second steps: A and B in group 1,
// C in group 2. Might (740, stackable) and Quickness (1187).
const fakeDetails = `{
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

func TestBuildDetails(t *testing.T) {
	b := &bench{T: t}
	d, err := buildDetails([]byte(fakeDetails))
	if err != nil {
		t.Fatal(err)
	}
	b.expect("steps", fmt.Sprint(d.DurationMS, d.StepMS, len(d.Players)), "2500 1000 3")
	a := d.Players[0]
	b.expect("targets by name, bosses first", d.Targets, "[{Boss 1 true false} {Second boss 1 true false} {Garde 2 false false} { 0 false true}]")
	read := func(l []*Quantity) (s []Quantity) {
		for _, q := range l {
			if q == nil {
				q = &Quantity{}
			}
			s = append(s, *q)
		}
		return
	}
	b.expect("damage per target, first hits included", read(a.Damage), "[{600 [20 280 300]} {100 [0 100 0]} {350 [100 50 200]} {150 [0 0 150]}]")
	b.expect("defiance", fmt.Sprint(d.Defiance, read(a.Defiance)), "true [{300 [0 300 0]} {0 []} {0 []} {50.5 [0 50.5 0]}]")
	b.expect("missing damage", read(d.Players[1].Damage), "[{0 []} {0 []} {0 []} {0 []}]")

	byID := map[int]Boon{}
	for _, x := range d.Boons {
		byID[x.ID] = x
	}
	b.expect("present boons only", len(byID), 2)
	might, quickness := byID[740], byID[1187]
	b.expect("stackable", fmt.Sprint(might.Stackable, quickness.Stackable), "true false")
	b.expect("stacks received", *might.Received[0], "{6 80 [5 10 0]}")
	b.expect("never received", might.Received[1] == nil, true)
	b.expect("stacks given to self", *might.Given[0].Self, "{6 0 [5 10 0]}")
	b.expect("duration received", *quickness.Received[2], "{80 0 [50 100 100]}")
	b.expect("duration given to the subgroup", *quickness.Given[0].Subgroup, "{40 0 [100 0 0]}")
	b.expect("duration given to the squad", *quickness.Given[0].Squad, "{60 0 [75 50 50]}")
	b.expect("nothing given", quickness.Given[1].Squad == nil, true)

	r := d.Replay
	b.expect("actors", len(r.Actors), 3)
	b.expect("boss", fmt.Sprint(r.Actors[0].Main, r.Actors[0].Positions, r.Actors[0].Dead, r.Actors[0].Absent, r.Actors[0].Health),
		"true [1.3 2 3 4] [[2400 2500]] [] [[0 100] [2000 40.5]]")
	b.expect("first position at the next step", r.Actors[1].StartMS, 600)
	b.expect("mechanics of this fight, where someone is", r.Mechanics, "[{Kick Coup [[100 2] [700 1]]}]")
	b.expect("downed player", fmt.Sprint(*r.Actors[2].Player, r.Actors[2].Downed), "0 [[1000 1500]]")
}

func TestBuildDetailsIncomplete(t *testing.T) {
	b := &bench{T: t}
	d, err := buildDetails([]byte(fightEI(7, true, "", 5000, "a.1")))
	b.expect("neither boons nor replay", fmt.Sprint(err, len(d.Players), len(d.Boons), d.Replay == nil, d.Defiance), "<nil> 1 0 true false")
	b.expect("targets without a remainder", d.Targets, "[{A 1 true false} {B 1 true false} {Sbire 1 false false}]")

	// Targets exceeding the total: no remainder is made up.
	r := distribute(Quantity{100, []float64{10, 90}}, []Quantity{{80, []float64{20, 60}}}, []int{0}, 2)
	b.expect("contradictory data", r[1] == nil, true)
	r = distribute(Quantity{Total: 100}, []Quantity{{80, []float64{20, 60}}}, []int{0}, 2)
	b.expect("total without a timeline", *r[1], "{20 []}")
	for _, raw := range []string{`{}`, `{"durationMS": 0}`, `[`} {
		if _, err := buildDetails([]byte(raw)); err == nil {
			t.Error("accepted: ", raw)
		}
	}
	for duration, step := range map[int64]int64{1: 1000, 300_000: 1000, 300_001: 2000, 600_000: 2000, 600_001: 3000, 18_000_000: 60_000, 18_000_001: 120_000} {
		b.expect(fmt.Sprint("step for ", duration), stepFor(duration), step)
	}
	// States outside the fight, or a short last step, do not overflow.
	x := make([]float64, 3)
	addAverages(x, statesEI{{-5000, 1}, {900, 0}, {2500, 1}, {99999, 0}}, 1000, 2600, 1)
	b.expect("bounded steps", fmt.Sprintf("%.3f", x), "[0.900 0.000 0.167]")
}

// On real conversions, outside the repository: the average of the steps gives back the totals of EI.
//
//	DETAILS_JSON='<dir>/*.json.gz'
func TestRealDetails(t *testing.T) {
	files, _ := filepath.Glob(os.Getenv("DETAILS_JSON"))
	if len(files) == 0 {
		t.Skip("DETAILS_JSON is not set")
	}
	for i, f := range files {
		raw, err := readGzip(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := buildDetails(raw)
		if err != nil {
			t.Fatal(err)
		}
		measures, worst := 0, 0.0
		check := func(value float64, e []float64) {
			sum := 0.0
			for k, v := range e {
				sum += v * float64(min(d.StepMS, d.DurationMS-int64(k)*d.StepMS))
			}
			measures++
			worst = max(worst, abs(sum/float64(d.DurationMS)-value))
		}
		for _, x := range d.Boons {
			for k := range d.Players {
				for _, m := range []*Metric{x.Received[k], x.Given[k].Self, x.Given[k].Subgroup, x.Given[k].Squad} {
					if m != nil {
						check(m.Value, m.Timeline)
					}
				}
			}
		}
		if worst > 0.1 {
			t.Errorf("file %d: gap of %.3f on a boon", i+1, worst)
		}
		// Total, then each target of the JSON: nothing gets lost in the groups.
		var e detailsEI
		json.Unmarshal(raw, &e)
		k, quantities := 0, 0
		for _, j := range e.Players {
			if j.IsFake || j.FriendlyNPC {
				continue
			}
			for _, x := range []struct {
				name  string
				l     []*Quantity
				total float64
				one   func(c int) float64
			}{
				{"damage", d.Players[k].Damage, j.DpsAll[0].Damage, func(c int) float64 { return j.DpsTargets[c][0].Damage }},
				{"defiance", d.Players[k].Defiance, valueOrZero(j.DpsAll[0].Defiance), func(c int) float64 { return valueOrZero(j.DpsTargets[c][0].Defiance) }},
			} {
				expected, sum := map[string]float64{}, 0.0
				for c, t := range e.Targets {
					if !t.IsFake {
						expected[rankEI.ReplaceAllString(t.Name, "")] += x.one(c)
					}
				}
				for g, q := range x.l {
					if q == nil {
						q = &Quantity{Timeline: []float64{0}}
					}
					quantities++
					sum += q.Total
					change := 0.0
					for _, v := range q.Timeline {
						change += v
					}
					if abs(change-q.Total) > 0.5 || !d.Targets[g].Other && abs(expected[d.Targets[g].Name]-q.Total) > 0.5 {
						t.Errorf("file %d: %s, player %d, target %d: %v", i+1, x.name, k, g, q.Total)
					}
				}
				if abs(sum-x.total) > 0.5 {
					t.Errorf("file %d: %s, player %d: %v instead of %v", i+1, x.name, k, sum, x.total)
				}
			}
			k++
		}
		light, _ := json.Marshal(d)
		t.Logf("file %d: %d boon measures, gap %.3f; %d quantities per target; step %d ms; %d KB instead of %d", i+1, measures, worst, quantities, d.StepMS, len(light)/1024, len(raw)/1024)
	}
}

func valueOrZero(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func abs(v float64) float64 { return max(v, -v) }

func TestDetailsRoute(t *testing.T) {
	b := mount(t, nil)
	b.send(fightEI(7, true, "2026-01-02 20:00:00 +00:00", 5000, "a.1", "b.2"))
	b.drain()
	code, v := b.call("GET", "/api/fights/1/details", b.token, nil)
	b.expect("details without boons or replay", fmt.Sprint(code, len(v["players"].([]any)), v["boons"], v["replay"]), "200 2 [] <nil>")
	code, v = b.call("GET", "/api/fights/9/details", b.token, nil)
	b.expect("unknown fight", fmt.Sprint(code, v["code"]), "404fight_not_found")

	r := httptest.NewRequest("GET", "/api/fights/1/details", nil)
	r.Header.Set("Authorization", "Bearer "+b.token)
	r.Header.Set("Accept-Encoding", "gzip, br")
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	z, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	var d Details
	b.expect("compressed response", fmt.Sprint(json.NewDecoder(z).Decode(&d), w.Header().Get("Content-Encoding"), d.DurationMS), "<nil>gzip5000")

	files, _ := filepath.Glob(b.db.absolutePath("json/*/*.gz"))
	for _, f := range files {
		os.Remove(f)
	}
	code, v = b.call("GET", "/api/fights/1/details", b.token, nil)
	b.expect("lost JSON", fmt.Sprint(code, v["code"]), "404details_unavailable")
}
