package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Who may upload, and the guilds of a player. A guild only labels fights: it is
// never a condition of access. Rules: memoire/compte-utilisateur.md.

// membershipDuration: beyond it, the API key must prove the guilds again.
const membershipDuration = 30 * 24 * time.Hour

var (
	errMembership  = refusal{http.StatusForbidden, "membership_expired", "guild membership must be proved again with the API key"}
	errNotVerified = refusal{http.StatusForbidden, "account_not_verified", "uploading logs requires a verified account"}
)

// recordedGuilds decides which guilds of a player are stored: all of them, in
// upper case, since labelling needs them. To store fewer, change only this
// function and the texts of the account page that tell the player.
func recordedGuilds(guilds []string) (l []string) {
	for _, g := range guilds {
		if g = strings.ToUpper(g); !slices.Contains(l, g) {
			l = append(l, g)
		}
	}
	return
}

// guildOfLog is the guild the sender represented in game, if they were a member
// of it when uploading, or their only guild. Empty: they can choose one.
func guildOfLog(name *string, member []string, represented map[string]string) string {
	if name != nil {
		if guild := strings.ToUpper(represented[*name]); slices.Contains(member, guild) {
			return guild
		}
	}
	if len(member) == 1 {
		return member[0]
	}
	return ""
}

// assignGuilds gives their guild to the uploads of a converted log. The caller has
// locked the row of the log: the conversion and a new upload follow each other, and
// the second one always sees the work of the first.
func assignGuilds(ctx context.Context, tx pgx.Tx, log int64) error {
	var represented map[string]string
	if err := tx.QueryRow(ctx, "SELECT represented_guilds FROM logs WHERE id = $1", log).Scan(&represented); err != nil || represented == nil {
		return err
	}
	type sentUpload struct {
		account int64
		name    *string
		guilds  []string
	}
	rows, err := tx.Query(ctx, "SELECT account_id, account_name, guild_ids FROM uploads WHERE log_id = $1 AND guild_id IS NULL", log)
	if err != nil {
		return err
	}
	uploads, err := pgx.CollectRows(rows, func(l pgx.CollectableRow) (e sentUpload, err error) {
		err = l.Scan(&e.account, &e.name, &e.guilds)
		return
	})
	if err != nil {
		return err
	}
	for _, e := range uploads {
		if _, err := tx.Exec(ctx, "UPDATE uploads SET guild_id = nullif($3, '') WHERE log_id = $1 AND account_id = $2 AND guild_id IS NULL",
			log, e.account, guildOfLog(e.name, e.guilds, represented)); err != nil {
			return err
		}
	}
	return nil
}

// recordUpload freezes who sends a log and their guilds at this moment.
func (a *API) recordUpload(ctx context.Context, tx pgx.Tx, log int64, j Token) error {
	if _, err := tx.Exec(ctx, "SELECT 1 FROM logs WHERE id = $1 FOR UPDATE", log); err != nil {
		return err
	}
	var name *string
	var verified bool
	var guilds []string
	if err := tx.QueryRow(ctx, `SELECT name, password_hash IS NOT NULL, ARRAY(SELECT guild_id FROM account_guilds
		WHERE account_id = accounts.id) FROM accounts WHERE id = $1`, *j.Account).Scan(&name, &verified, &guilds); err != nil {
		return err
	}
	if !verified {
		return errNotVerified // account deleted during the upload
	}
	// Sent again by the same player: an already assigned log no longer changes. Otherwise,
	// the upload counts again, for example after proving another guild.
	if _, err := tx.Exec(ctx, `INSERT INTO uploads (log_id, account_id, account_name, guild_ids) VALUES ($1, $2, $3, $4)
		ON CONFLICT (log_id, account_id) DO UPDATE SET account_name = excluded.account_name, guild_ids = excluded.guild_ids
		WHERE uploads.guild_id IS NULL AND (SELECT represented_guilds IS NOT NULL FROM logs WHERE id = $1)`, log, *j.Account, name, guilds); err != nil {
		return err
	}
	if err := assignGuilds(ctx, tx, log); err != nil {
		return err
	}
	return a.extendDevice(ctx, tx, j)
}

// guildsOf returns the guilds of an account and the date of their proof.
// Inside a transaction, e must be that transaction: asking the pool for a second
// connection while holding one blocks everybody once the pool is empty.
func (a *API) guildsOf(ctx context.Context, e queryRower, account int64) (guilds []string, provenAt time.Time, err error) {
	err = e.QueryRow(ctx, `SELECT membership_verified_at, ARRAY(SELECT guild_id FROM account_guilds
		WHERE account_id = accounts.id) FROM accounts WHERE id = $1`, account).Scan(&provenAt, &guilds)
	return
}

// readableGuilds returns the guilds to which this token may assign fights,
// possibly none. Reading fights needs none: it is public.
func (a *API) readableGuilds(ctx context.Context, e queryRower, j Token) ([]string, error) {
	guilds, provenAt, err := a.guildsOf(ctx, e, *j.Account)
	switch {
	case err != nil:
		return nil, err
	case time.Since(provenAt) > membershipDuration:
		return nil, errMembership
	}
	return guilds, nil
}

// mayUpload is checked at each upload. The date of the proof does not count there:
// a PC keeps sending even if its player does not go through the site.
func mayUpload(j Token) error {
	if !j.Verified {
		return errNotVerified
	}
	return nil
}

// saveGuilds stores the proven guilds, possibly none.
func (a *API) saveGuilds(ctx context.Context, tx pgx.Tx, account int64, guilds []string) error {
	if _, err := tx.Exec(ctx, "UPDATE accounts SET membership_verified_at = now() WHERE id = $1", account); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM account_guilds WHERE account_id = $1", account); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO account_guilds (account_id, guild_id) SELECT $1, unnest($2::text[])", account, guilds); err != nil {
		return err
	}
	return assignSingleGuild(ctx, tx, account)
}
