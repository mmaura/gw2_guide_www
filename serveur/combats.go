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
func (b *Base) enregistrerCombat(ctx context.Context, t travail, r Resume, tolerance time.Duration) error {
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		// Un combat à la fois par boss : deux joueurs envoient souvent le même
		// au même moment, et deux exemplaires le convertiraient en double.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, $2)", verrouCombats, r.BossID); err != nil {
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
		res, err := tx.Exec(ctx, `UPDATE logs SET etat = $1, erreur = '', version_ei = $2, combat_id = $3, chemin_json = $4,
			bail = NULL, bail_fin = NULL, portees = $7 WHERE id = $5 AND bail = $6`, termine, r.VersionEI, id, cheminJSON(t.sha), t.id, t.bail, string(portees))
		if err == nil && res.RowsAffected() == 0 {
			err = errBailPerdu
		}
		if err != nil {
			return err
		}
		return etiqueter(ctx, tx, t.id)
	})
}

func rattacher(ctx context.Context, tx pgx.Tx, logID int64, r Resume, tolerance time.Duration) (id int64, err error) {
	comptes := r.Comptes()
	var duree int64
	var resultat string
	err = tx.QueryRow(ctx, `SELECT id, resultat, duree_ms FROM combats
		WHERE boss_id = $1 AND debut BETWEEN $2 AND $3 AND comptes = $4
		ORDER BY greatest(debut - $5::timestamptz, $5::timestamptz - debut), id LIMIT 1`,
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
		err = tx.QueryRow(ctx, `INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle,
			debut, duree_ms, vie_restante, cibles, comptes, log_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`, valeurs...).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE combats SET boss_id = $1, boss_nom = $2, resultat = $3, cm = $4,
			cm_legendaire = $5, echelle = $6, debut = $7, duree_ms = $8, vie_restante = $9, cibles = $10,
			comptes = $11, log_id = $12 WHERE id = $13`, append(valeurs, id)...)
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM joueurs WHERE combat_id = $1", id); err != nil {
		return 0, err
	}
	for _, j := range r.Joueurs {
		if _, err := tx.Exec(ctx, `INSERT INTO joueurs (combat_id, compte, personnage, specialisation, groupe)
			VALUES ($1, $2, $3, $4, $5)`, id, j.Compte, j.Personnage, j.Specialisation, j.Groupe); err != nil {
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
	Joueurs      []Joueur        `json:"players,omitempty"`
	Logs         []int64         `json:"logs,omitempty"`
}

const colonnesCombat = `id, boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms,
	vie_restante, cibles, (SELECT count(*) FROM logs WHERE combat_id = combats.id)`

type ligne interface{ Scan(...any) error }

func lireCombat(l ligne) (c Combat, err error) {
	var debut time.Time
	var cibles []byte
	err = l.Scan(&c.ID, &c.BossID, &c.BossNom, &c.Resultat, &c.CM, &c.CMLegendaire, &c.Echelle,
		&debut, &c.DureeMS, &c.VieRestante, &cibles, &c.NbLogs)
	c.Debut, c.Cibles = date(debut), cibles
	return
}
