package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Droits d'un joueur, tirés de ses guildes. Règles : memoire/compte-utilisateur.md.

// dureeAppartenance : au-delà, la clé API doit prouver de nouveau les guildes.
const dureeAppartenance = 30 * 24 * time.Hour

var (
	errAppartenance = refus{http.StatusForbidden, "membership_expired", "guild membership must be proved again with the API key"}
	errGuilde       = refus{http.StatusForbidden, "not_in_guild", "this account is not a member of an allowed guild"}
	errNonVerifie   = refus{http.StatusForbidden, "account_not_verified", "uploading logs requires a verified account"}
)

// admises garde, en majuscules, les seules guildes qui ont un historique ici.
// Les autres guildes d'un joueur ne sont pas enregistrées.
func (a *API) admises(guildes []string) (l []string) {
	for _, g := range guildes {
		if g = strings.ToUpper(g); slices.Contains(a.config.Guildes, g) && !slices.Contains(l, g) {
			l = append(l, g)
		}
	}
	return
}

// combatVisible est la condition SQL « combat d'une des guildes du paramètre
// $n » : un de ses logs lui appartient.
func combatVisible(n int) string {
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM logs l JOIN uploads e ON e.log_id = l.id
		WHERE l.fight_id = fights.id AND e.guild_id = ANY($%d::text[]))`, n)
}

// guildeDuLog est la guilde que l'expéditeur portait en jeu, s'il en était
// membre à l'envoi, ou sa seule guilde admise. Vide : c'est à lui de choisir.
func guildeDuLog(nom *string, membre []string, portees map[string]string) string {
	if nom != nil {
		if portee := strings.ToUpper(portees[*nom]); slices.Contains(membre, portee) {
			return portee
		}
	}
	if len(membre) == 1 {
		return membre[0]
	}
	return ""
}

// etiqueter donne leur guilde aux envois d'un log converti. L'appelant a
// verrouillé la ligne du log : la conversion et un nouvel envoi se suivent, et
// le second voit toujours le travail du premier.
func etiqueter(ctx context.Context, tx pgx.Tx, log int64) error {
	var portees map[string]string
	if err := tx.QueryRow(ctx, "SELECT represented_guilds FROM logs WHERE id = $1", log).Scan(&portees); err != nil || portees == nil {
		return err
	}
	type envoye struct {
		compte  int64
		nom     *string
		guildes []string
	}
	lignes, err := tx.Query(ctx, "SELECT account_id, account_name, guild_ids FROM uploads WHERE log_id = $1 AND guild_id IS NULL", log)
	if err != nil {
		return err
	}
	envois, err := pgx.CollectRows(lignes, func(l pgx.CollectableRow) (e envoye, err error) {
		err = l.Scan(&e.compte, &e.nom, &e.guildes)
		return
	})
	if err != nil {
		return err
	}
	for _, e := range envois {
		if _, err := tx.Exec(ctx, "UPDATE uploads SET guild_id = nullif($3, '') WHERE log_id = $1 AND account_id = $2 AND guild_id IS NULL",
			log, e.compte, guildeDuLog(e.nom, e.guildes, portees)); err != nil {
			return err
		}
	}
	return nil
}

// noterEnvoi fige qui envoie un log et ses guildes à ce moment.
func (a *API) noterEnvoi(ctx context.Context, tx pgx.Tx, log int64, j Jeton) error {
	if _, err := tx.Exec(ctx, "SELECT 1 FROM logs WHERE id = $1 FOR UPDATE", log); err != nil {
		return err
	}
	var nom *string
	var guildes []string
	if err := tx.QueryRow(ctx, `SELECT name, ARRAY(SELECT guild_id FROM account_guilds
		WHERE account_id = accounts.id AND guild_id = ANY($2::text[])) FROM accounts WHERE id = $1`,
		*j.Compte, a.config.Guildes).Scan(&nom, &guildes); err != nil {
		return err
	}
	if len(guildes) == 0 {
		return errGuilde // départ constaté pendant l'envoi
	}
	// Renvoyé par le même joueur : un log déjà attribué ne change plus. Sinon,
	// l'envoi compte de nouveau, par exemple après avoir prouvé une autre guilde.
	if _, err := tx.Exec(ctx, `INSERT INTO uploads (log_id, account_id, account_name, guild_ids) VALUES ($1, $2, $3, $4)
		ON CONFLICT (log_id, account_id) DO UPDATE SET account_name = excluded.account_name, guild_ids = excluded.guild_ids
		WHERE uploads.guild_id IS NULL AND (SELECT represented_guilds IS NOT NULL FROM logs WHERE id = $1)`, log, *j.Compte, nom, guildes); err != nil {
		return err
	}
	return etiqueter(ctx, tx, log)
}

// guildesDe rend les guildes encore admises d'un compte et la date de leur preuve.
// Inside a transaction, e must be that transaction: asking the pool for a second
// connection while holding one blocks everybody once the pool is empty.
func (a *API) guildesDe(ctx context.Context, e executeur, compte int64) (guildes []string, prouveesLe time.Time, err error) {
	err = e.QueryRow(ctx, `SELECT membership_verified_at, ARRAY(SELECT guild_id FROM account_guilds
		WHERE account_id = accounts.id AND guild_id = ANY($2::text[])) FROM accounts WHERE id = $1`,
		compte, a.config.Guildes).Scan(&prouveesLe, &guildes)
	return
}

// guildesLisibles rend les guildes dont ce jeton peut lire les combats.
func (a *API) guildesLisibles(ctx context.Context, e executeur, j Jeton) ([]string, error) {
	guildes, prouveesLe, err := a.guildesDe(ctx, e, *j.Compte)
	switch {
	case err != nil:
		return nil, err
	case time.Since(prouveesLe) > dureeAppartenance:
		return nil, errAppartenance
	case len(guildes) == 0:
		return nil, errGuilde
	}
	return guildes, nil
}

// peutEnvoyer est contrôlé à chaque envoi. La date de la preuve n'y compte pas :
// un PC continue d'envoyer même si son joueur ne passe pas par le site.
func (a *API) peutEnvoyer(ctx context.Context, j Jeton) error {
	if !j.Verifie {
		return errNonVerifie
	}
	guildes, _, err := a.guildesDe(ctx, a.base, *j.Compte)
	if err == nil && len(guildes) == 0 {
		err = errGuilde
	}
	return err
}

// enregistrerGuildes note les guildes prouvées. Sans guilde admise, le joueur
// est parti : ses appareils s'arrêtent.
func (a *API) enregistrerGuildes(ctx context.Context, tx pgx.Tx, compte int64, guildes []string) error {
	if _, err := tx.Exec(ctx, "UPDATE accounts SET membership_verified_at = now() WHERE id = $1", compte); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM account_guilds WHERE account_id = $1", compte); err != nil {
		return err
	}
	if len(guildes) == 0 {
		_, err := tx.Exec(ctx, "UPDATE tokens SET revoked_at = now() WHERE account_id = $1 AND kind = 'device' AND revoked_at IS NULL", compte)
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO account_guilds (account_id, guild_id) SELECT $1, unnest($2::text[])", compte, guildes); err != nil {
		return err
	}
	if err := classerSeules(ctx, tx, compte, a.config.Guildes); err != nil {
		return err
	}
	// Appartenance prouvée : les appareils encore actifs sont prolongés.
	_, err := tx.Exec(ctx, "UPDATE tokens SET expires_at = $2 WHERE account_id = $1 AND kind = 'device' AND "+jetonActif,
		compte, time.Now().Add(a.config.DureeAppareil))
	return err
}
