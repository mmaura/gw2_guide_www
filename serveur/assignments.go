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

// Fights to assign: the guild represented in game did not fit and the sender
// had several. They may choose on the site, without obligation. Rule: memoire/compte-utilisateur.md.

const maxAssignment = 100 // fights returned, or assigned, at once

var errAssignment = refusal{http.StatusConflict, "not_assignable", "one of these fights no longer needs an assignment, or cannot be assigned to this guild"}

// candidates is the SQL condition "upload e of a converted log, without a guild",
// with the list of its still possible guilds: those of the upload the account
// ($1) is still a member of.
const candidates = `FROM uploads e JOIN logs l ON l.id = e.log_id AND l.represented_guilds IS NOT NULL
	CROSS JOIN LATERAL (SELECT array_agg(g.guild_id ORDER BY g.guild_id) AS ids FROM account_guilds g
		WHERE g.account_id = e.account_id AND g.guild_id = ANY(e.guild_ids)) eligible
	WHERE e.account_id = $1 AND e.guild_id IS NULL`

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// assignSingleGuild settles the uploads left with only one possible guild.
func assignSingleGuild(ctx context.Context, e execer, account int64) error {
	_, err := e.Exec(ctx, `UPDATE uploads SET guild_id = single.id FROM (SELECT e.log_id, eligible.ids[1] AS id `+candidates+`
		AND cardinality(eligible.ids) = 1) single
		WHERE uploads.log_id = single.log_id AND uploads.account_id = $1 AND uploads.guild_id IS NULL`, account)
	return err
}

type unassignedLog struct {
	LogID      int64    `json:"log_id"`
	BossID     int      `json:"boss_id"`
	BossName   string   `json:"boss_name"`
	Result     string   `json:"result"`
	Start      string   `json:"started_at"`
	DurationMS int64    `json:"duration_ms"`
	Guilds     []string `json:"guild_ids"`
}

// assignments lists the fights of the player to assign, from the newest to the oldest.
func (a *API) assignments(w http.ResponseWriter, r *http.Request) {
	ctx, j := r.Context(), tokenFrom(r)
	if _, err := a.readableGuilds(ctx, a.db, j); err != nil {
		a.fail(w, r, err)
		return
	}
	// A guild may have been left between an upload and its conversion.
	err := assignSingleGuild(ctx, a.db, *j.Account)
	total := 0
	list := []unassignedLog{}
	if err == nil {
		list, err = queryAll(ctx, a.db, func(l row) (c unassignedLog, err error) {
			var start time.Time
			err = l.Scan(&c.LogID, &c.BossID, &c.BossName, &c.Result, &start, &c.DurationMS, &c.Guilds, &total)
			c.Start = date(start)
			return
		}, `SELECT s.log_id, c.boss_id, c.boss_name, c.result, c.started_at, c.duration_ms, s.ids, count(*) OVER ()
			FROM (SELECT e.log_id, l.fight_id, eligible.ids `+candidates+` AND cardinality(eligible.ids) > 1) s
			JOIN fights c ON c.id = s.fight_id ORDER BY c.started_at DESC, s.log_id DESC LIMIT $2`, *j.Account, maxAssignment)
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "fights": list})
}

// assign gives a guild to one or several fights: all, or none.
func (a *API) assign(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Logs    []int64 `json:"logs"`
		GuildID string  `json:"guild_id"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	slices.Sort(q.Logs)
	q.Logs = slices.Compact(q.Logs)
	if len(q.Logs) == 0 || len(q.Logs) > maxAssignment {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "1 to 100 fights expected")
		return
	}
	ctx, j := r.Context(), tokenFrom(r)
	// The account is locked: neither a second choice nor leaving a guild can
	// happen between the check and the write.
	err := a.withAccount(ctx, j, func(tx pgx.Tx, c accountRow) error {
		if _, err := a.readableGuilds(ctx, tx, j); err != nil {
			return err
		}
		res, err := tx.Exec(ctx, `UPDATE uploads SET guild_id = $3 FROM (SELECT e.log_id, eligible.ids `+candidates+`) s
			WHERE uploads.log_id = s.log_id AND uploads.account_id = $1 AND uploads.guild_id IS NULL
			AND s.log_id = ANY($2) AND $3 = ANY(s.ids)`, c.ID, q.Logs, strings.ToUpper(q.GuildID))
		if err == nil && res.RowsAffected() != int64(len(q.Logs)) {
			err = errAssignment
		}
		return err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"assigned": len(q.Logs)})
}
