package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Combats à classer : la guilde portée en jeu ne convenait pas et l'expéditeur
// en avait plusieurs. Il choisit sur le site. Règle : memoire/compte-utilisateur.md.

const maxClassement = 100 // combats rendus, ou classés, en une fois

var errClassement = refus{http.StatusConflict, "not_assignable", "one of these fights no longer needs an assignment, or cannot be assigned to this guild"}

// candidates est la condition SQL « envoi e d'un log converti, sans guilde »,
// avec la liste de ses guildes encore possibles : celles de l'envoi, toujours
// admises ($2) et dont le compte ($1) est toujours membre.
const candidates = `FROM uploads e JOIN logs l ON l.id = e.log_id AND l.represented_guilds IS NOT NULL
	CROSS JOIN LATERAL (SELECT array_agg(g.guild_id ORDER BY g.guild_id) AS ids FROM account_guilds g
		WHERE g.account_id = e.account_id AND g.guild_id = ANY(e.guild_ids) AND g.guild_id = ANY($2::text[])) possibles
	WHERE e.account_id = $1 AND e.guild_id IS NULL`

type faiseur interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// classerSeules règle les envois auxquels il ne reste qu'une guilde possible.
func classerSeules(ctx context.Context, e faiseur, compte int64, admises []string) error {
	_, err := e.Exec(ctx, `UPDATE uploads SET guild_id = seule.id FROM (SELECT e.log_id, possibles.ids[1] AS id `+candidates+`
		AND cardinality(possibles.ids) = 1) seule
		WHERE uploads.log_id = seule.log_id AND uploads.account_id = $1 AND uploads.guild_id IS NULL`, compte, admises)
	return err
}

type aClasser struct {
	LogID    int64    `json:"log_id"`
	BossID   int      `json:"boss_id"`
	BossNom  string   `json:"boss_name"`
	Resultat string   `json:"result"`
	Debut    string   `json:"started_at"`
	DureeMS  int64    `json:"duration_ms"`
	Guildes  []string `json:"guild_ids"`
}

// classements liste les combats à classer du joueur, du plus récent au plus ancien.
func (a *API) classements(w http.ResponseWriter, r *http.Request) {
	ctx, j := r.Context(), jetonDe(r)
	if _, err := a.guildesLisibles(ctx, a.base, j); err != nil {
		a.echec(w, r, err)
		return
	}
	// Une guilde a pu être retirée des réglages depuis la dernière preuve.
	err := classerSeules(ctx, a.base, *j.Compte, a.config.Guildes)
	total := 0
	liste := []aClasser{}
	if err == nil {
		liste, err = lister(ctx, a.base, func(l ligne) (c aClasser, err error) {
			var debut time.Time
			err = l.Scan(&c.LogID, &c.BossID, &c.BossNom, &c.Resultat, &debut, &c.DureeMS, &c.Guildes, &total)
			c.Debut = date(debut)
			return
		}, `SELECT s.log_id, c.boss_id, c.boss_name, c.result, c.started_at, c.duration_ms, s.ids, count(*) OVER ()
			FROM (SELECT e.log_id, l.fight_id, possibles.ids `+candidates+` AND cardinality(possibles.ids) > 1) s
			JOIN fights c ON c.id = s.fight_id ORDER BY c.started_at DESC, s.log_id DESC LIMIT $3`, *j.Compte, a.config.Guildes, maxClassement)
	}
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"total": total, "fights": liste})
}

// classer donne une guilde à un ou plusieurs combats : tous, ou aucun.
func (a *API) classer(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Logs   []int64 `json:"logs"`
		Guilde string  `json:"guild_id"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	slices.Sort(q.Logs)
	q.Logs = slices.Compact(q.Logs)
	if len(q.Logs) == 0 || len(q.Logs) > maxClassement {
		erreurCode(w, http.StatusBadRequest, "bad_request", "1 to 100 fights expected")
		return
	}
	ctx, j := r.Context(), jetonDe(r)
	// Le compte est verrouillé : ni un second choix, ni un départ de guilde ne
	// passent entre le contrôle et l'écriture.
	err := a.avecCompte(ctx, j, func(tx pgx.Tx, c compte) error {
		if _, err := a.guildesLisibles(ctx, tx, j); err != nil {
			return err
		}
		res, err := tx.Exec(ctx, `UPDATE uploads SET guild_id = $4 FROM (SELECT e.log_id, possibles.ids `+candidates+`) s
			WHERE uploads.log_id = s.log_id AND uploads.account_id = $1 AND uploads.guild_id IS NULL
			AND s.log_id = ANY($3) AND $4 = ANY(s.ids)`, c.ID, a.config.Guildes, q.Logs, strings.ToUpper(q.Guilde))
		if err == nil && res.RowsAffected() != int64(len(q.Logs)) {
			err = errClassement
		}
		return err
	})
	if err != nil {
		a.echec(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]int{"assigned": len(q.Logs)})
}
