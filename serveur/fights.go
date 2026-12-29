package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// saveFight completes a log and attaches it to its fight.
//
// Two logs describe the same fight if the boss and the set of accounts are
// identical and if the starts are close. Rule to be confirmed with real logs
// recorded by two players.
func (b *Database) saveFight(ctx context.Context, t job, r Summary, tolerance time.Duration) error {
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		// One fight at a time per boss: two players often send the same one at
		// the same moment, and two instances would convert it twice.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, $2)", fightsLock, r.BossID); err != nil {
			return err
		}
		id, err := attachToFight(ctx, tx, t.id, r, tolerance)
		if err != nil {
			return err
		}
		represented, err := json.Marshal(r.Represented)
		if err != nil {
			return err
		}
		res, err := tx.Exec(ctx, `UPDATE logs SET status = $1, error = '', ei_version = $2, fight_id = $3, json_path = $4,
			lease = NULL, lease_expires_at = NULL, represented_guilds = $7 WHERE id = $5 AND lease = $6`, statusDone, r.EIVersion, id, jsonPath(t.sha), t.id, t.lease, string(represented))
		if err == nil && res.RowsAffected() == 0 {
			err = errLeaseLost
		}
		if err != nil {
			return err
		}
		return assignGuilds(ctx, tx, t.id)
	})
}

func attachToFight(ctx context.Context, tx pgx.Tx, logID int64, r Summary, tolerance time.Duration) (id int64, err error) {
	accountNames := r.AccountNames()
	var duration int64
	var result string
	err = tx.QueryRow(ctx, `SELECT id, result, duration_ms FROM fights
		WHERE boss_id = $1 AND started_at BETWEEN $2 AND $3 AND account_names = $4
		ORDER BY greatest(started_at - $5::timestamptz, $5::timestamptz - started_at), id LIMIT 1`,
		r.BossID, r.Start.Add(-tolerance), r.Start.Add(tolerance), accountNames, r.Start).
		Scan(&id, &result, &duration)
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return 0, err
	}

	own := "try"
	if r.Down {
		own = "down"
	}
	// The most complete log describes the fight: a down wins over a try (player
	// disconnected before the end), then the longest one.
	if !isNew && !(own == "down" && result == "try") && !(own == result && r.DurationMS > duration) {
		return id, nil
	}
	targets, err := json.Marshal(r.Targets)
	if err != nil {
		return 0, err
	}
	values := []any{r.BossID, r.BossName, own, r.CM, r.LegendaryCM, r.FractalScale, r.Start, r.DurationMS,
		r.HealthLeft, string(targets), accountNames, logID}
	if isNew {
		err = tx.QueryRow(ctx, `INSERT INTO fights (boss_id, boss_name, result, cm, legendary_cm, fractal_scale,
			started_at, duration_ms, health_left, targets, account_names, log_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`, values...).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE fights SET boss_id = $1, boss_name = $2, result = $3, cm = $4,
			legendary_cm = $5, fractal_scale = $6, started_at = $7, duration_ms = $8, health_left = $9, targets = $10,
			account_names = $11, log_id = $12 WHERE id = $13`, append(values, id)...)
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM players WHERE fight_id = $1", id); err != nil {
		return 0, err
	}
	for _, j := range r.Players {
		if _, err := tx.Exec(ctx, `INSERT INTO players (fight_id, account_name, character_name, specialization, subgroup)
			VALUES ($1, $2, $3, $4, $5)`, id, j.AccountName, j.CharacterName, j.Specialization, j.Subgroup); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// Fight is the shape returned by the API.
type Fight struct {
	ID           int64           `json:"id"`
	BossID       int             `json:"boss_id"`
	BossName     string          `json:"boss_name"`
	Result       string          `json:"result"`
	CM           bool            `json:"cm"`
	LegendaryCM  bool            `json:"legendary_cm"`
	FractalScale int             `json:"fractal_scale"`
	Start        string          `json:"started_at"`
	DurationMS   int64           `json:"duration_ms"`
	HealthLeft   *float64        `json:"health_left"`
	Targets      json.RawMessage `json:"targets"`
	LogCount     int             `json:"log_count"`
	Players      []Player        `json:"players,omitempty"`
	Logs         []int64         `json:"logs,omitempty"`
}

const fightColumns = `id, boss_id, boss_name, result, cm, legendary_cm, fractal_scale, started_at, duration_ms,
	health_left, targets, (SELECT count(*) FROM logs WHERE fight_id = fights.id)`

type row interface{ Scan(...any) error }

func readFight(l row) (c Fight, err error) {
	var start time.Time
	var targets []byte
	err = l.Scan(&c.ID, &c.BossID, &c.BossName, &c.Result, &c.CM, &c.LegendaryCM, &c.FractalScale,
		&start, &c.DurationMS, &c.HealthLeft, &targets, &c.LogCount)
	c.Start, c.Targets = date(start), targets
	return
}
