package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// enregistrerCombat termine un log et le rattache à son combat.
//
// Deux logs décrivent le même combat si le boss et l'ensemble des comptes sont
// identiques et si les débuts sont proches. Règle à confirmer avec de vrais
// logs enregistrés par deux joueurs.
func (b *Database) enregistrerCombat(ctx context.Context, t travail, r Resume, tolerance time.Duration) error {
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		// Un combat à la fois par boss : deux joueurs envoient souvent le même
		// au même moment, et deux exemplaires le convertiraient en double.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, $2)", fightsLock, r.BossID); err != nil {
			return err
		}
		id, err := rattacher(ctx, tx, t.id, r, tolerance)
		if err != nil {
			return err
		}
		portees, err := json.Marshal(r.Portees)
		if err != nil {
			return err
		}
		res, err := tx.Exec(ctx, `UPDATE logs SET status = $1, error = '', ei_version = $2, fight_id = $3, json_path = $4,
			lease = NULL, lease_expires_at = NULL, represented_guilds = $7 WHERE id = $5 AND lease = $6`, statusDone, r.VersionEI, id, jsonPath(t.sha), t.id, t.bail, string(portees))
		if err == nil && res.RowsAffected() == 0 {
			err = errBailPerdu
		}
		if err != nil {
			return err
		}
		return assignGuilds(ctx, tx, t.id)
	})
}

func rattacher(ctx context.Context, tx pgx.Tx, logID int64, r Resume, tolerance time.Duration) (id int64, err error) {
	comptes := r.Comptes()
	var duree int64
	var resultat string
	err = tx.QueryRow(ctx, `SELECT id, result, duration_ms FROM fights
		WHERE boss_id = $1 AND started_at BETWEEN $2 AND $3 AND account_names = $4
		ORDER BY greatest(started_at - $5::timestamptz, $5::timestamptz - started_at), id LIMIT 1`,
		r.BossID, r.Debut.Add(-tolerance), r.Debut.Add(tolerance), comptes, r.Debut).
		Scan(&id, &resultat, &duree)
	nouveau := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !nouveau {
		return 0, err
	}

	sien := "try"
	if r.Down {
		sien = "down"
	}
	// Le log le plus complet décrit le combat : un down l'emporte sur un try
	// (joueur déconnecté avant la fin), puis le plus long.
	if !nouveau && !(sien == "down" && resultat == "try") && !(sien == resultat && r.DureeMS > duree) {
		return id, nil
	}
	cibles, err := json.Marshal(r.Cibles)
	if err != nil {
		return 0, err
	}
	valeurs := []any{r.BossID, r.BossNom, sien, r.CM, r.CMLegendaire, r.Echelle, r.Debut, r.DureeMS,
		r.VieRestante, string(cibles), comptes, logID}
	if nouveau {
		err = tx.QueryRow(ctx, `INSERT INTO fights (boss_id, boss_name, result, cm, legendary_cm, fractal_scale,
			started_at, duration_ms, health_left, targets, account_names, log_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`, valeurs...).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE fights SET boss_id = $1, boss_name = $2, result = $3, cm = $4,
			legendary_cm = $5, fractal_scale = $6, started_at = $7, duration_ms = $8, health_left = $9, targets = $10,
			account_names = $11, log_id = $12 WHERE id = $13`, append(valeurs, id)...)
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

// Combat est la forme rendue par l'API.
type Combat struct {
	ID           int64           `json:"id"`
	BossID       int             `json:"boss_id"`
	BossNom      string          `json:"boss_name"`
	Resultat     string          `json:"result"`
	CM           bool            `json:"cm"`
	CMLegendaire bool            `json:"legendary_cm"`
	Echelle      int             `json:"fractal_scale"`
	Debut        string          `json:"started_at"`
	DureeMS      int64           `json:"duration_ms"`
	VieRestante  *float64        `json:"health_left"`
	Cibles       json.RawMessage `json:"targets"`
	NbLogs       int             `json:"log_count"`
	Players      []Player        `json:"players,omitempty"`
	Logs         []int64         `json:"logs,omitempty"`
}

const fightColumns = `id, boss_id, boss_name, result, cm, legendary_cm, fractal_scale, started_at, duration_ms,
	health_left, targets, (SELECT count(*) FROM logs WHERE fight_id = fights.id)`

type row interface{ Scan(...any) error }

func readFight(l row) (c Combat, err error) {
	var debut time.Time
	var cibles []byte
	err = l.Scan(&c.ID, &c.BossID, &c.BossNom, &c.Resultat, &c.CM, &c.CMLegendaire, &c.Echelle,
		&debut, &c.DureeMS, &c.VieRestante, &cibles, &c.NbLogs)
	c.Debut, c.Cibles = date(debut), cibles
	return
}
