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
	errAppartenance = refus{http.StatusForbidden, "appartenance", "appartenance à la guilde à prouver de nouveau avec la clé API"}
	errGuilde       = refus{http.StatusForbidden, "guilde", "ce compte n'est pas membre de la guilde"}
	errNonVerifie   = refus{http.StatusForbidden, "non_verifie", "l'envoi de logs demande un compte vérifié"}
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
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM logs l JOIN envois e ON e.log_id = l.id
		WHERE l.combat_id = combats.id AND e.guilde_id = ANY($%d::text[]))`, n)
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
	if err := tx.QueryRow(ctx, "SELECT portees FROM logs WHERE id = $1", log).Scan(&portees); err != nil || portees == nil {
		return err
	}
	type envoye struct {
		compte  int64
		nom     *string
		guildes []string
	}
	lignes, err := tx.Query(ctx, "SELECT compte_id, nom, guildes FROM envois WHERE log_id = $1 AND guilde_id IS NULL", log)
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
		if _, err := tx.Exec(ctx, "UPDATE envois SET guilde_id = nullif($3, '') WHERE log_id = $1 AND compte_id = $2 AND guilde_id IS NULL",
			log, e.compte, guildeDuLog(e.nom, e.guildes, portees)); err != nil {
			return err
		}
	}
	return nil
}

// noterEnvoi fige qui envoie un log et ses guildes à ce moment. Un jeton
// d'administration n'a pas de compte : son log n'est à aucune guilde, tant
// qu'un membre ne l'envoie pas aussi.
func (a *API) noterEnvoi(ctx context.Context, tx pgx.Tx, log int64, j Jeton) error {
	if j.Compte == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM logs WHERE id = $1 FOR UPDATE", log); err != nil {
		return err
	}
	var nom *string
	var guildes []string
	if err := tx.QueryRow(ctx, `SELECT nom, ARRAY(SELECT guilde_id FROM compte_guildes
		WHERE compte_id = comptes.id AND guilde_id = ANY($2::text[])) FROM comptes WHERE id = $1`,
		*j.Compte, a.config.Guildes).Scan(&nom, &guildes); err != nil {
		return err
	}
	if len(guildes) == 0 {
		return errGuilde // départ constaté pendant l'envoi
	}
	// Renvoyé par le même joueur : un log déjà attribué ne change plus. Sinon,
	// l'envoi compte de nouveau, par exemple après avoir prouvé une autre guilde.
	if _, err := tx.Exec(ctx, `INSERT INTO envois (log_id, compte_id, nom, guildes) VALUES ($1, $2, $3, $4)
		ON CONFLICT (log_id, compte_id) DO UPDATE SET nom = excluded.nom, guildes = excluded.guildes
		WHERE envois.guilde_id IS NULL AND (SELECT portees IS NOT NULL FROM logs WHERE id = $1)`, log, *j.Compte, nom, guildes); err != nil {
		return err
	}
	return etiqueter(ctx, tx, log)
}

// guildesDe rend les guildes encore admises d'un compte et la date de leur preuve.
func (a *API) guildesDe(ctx context.Context, compte int64) (guildes []string, prouveesLe time.Time, err error) {
	err = a.base.QueryRow(ctx, `SELECT verifie_le, ARRAY(SELECT guilde_id FROM compte_guildes
		WHERE compte_id = comptes.id AND guilde_id = ANY($2::text[])) FROM comptes WHERE id = $1`,
		compte, a.config.Guildes).Scan(&prouveesLe, &guildes)
	return
}

// guildesLisibles rend les guildes dont ce jeton peut lire les combats. Un jeton
// d'administration, sans compte, n'est pas limité : l'appelant le traite à part.
func (a *API) guildesLisibles(ctx context.Context, j Jeton) ([]string, error) {
	if j.Compte == nil {
		return nil, nil
	}
	guildes, prouveesLe, err := a.guildesDe(ctx, *j.Compte)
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
	if j.Compte == nil {
		return nil
	}
	if !j.Verifie {
		return errNonVerifie
	}
	guildes, _, err := a.guildesDe(ctx, *j.Compte)
	if err == nil && len(guildes) == 0 {
		err = errGuilde
	}
	return err
}

// enregistrerGuildes note les guildes prouvées. Sans guilde admise, le joueur
// est parti : ses sessions par clé et ses appareils s'arrêtent.
func (a *API) enregistrerGuildes(ctx context.Context, tx pgx.Tx, compte int64, guildes []string) error {
	if _, err := tx.Exec(ctx, "UPDATE comptes SET verifie_le = now() WHERE id = $1", compte); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM compte_guildes WHERE compte_id = $1", compte); err != nil {
		return err
	}
	if len(guildes) == 0 {
		_, err := tx.Exec(ctx, "UPDATE jetons SET revoque_le = now() WHERE compte_id = $1 AND genre IN ('cle', 'appareil') AND revoque_le IS NULL", compte)
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO compte_guildes (compte_id, guilde_id) SELECT $1, unnest($2::text[])", compte, guildes); err != nil {
		return err
	}
	if err := classerSeules(ctx, tx, compte, a.config.Guildes); err != nil {
		return err
	}
	// Appartenance prouvée : les appareils encore actifs sont prolongés.
	_, err := tx.Exec(ctx, "UPDATE jetons SET expire_le = $2 WHERE compte_id = $1 AND genre = 'appareil' AND "+jetonActif,
		compte, time.Now().Add(a.config.DureeAppareil))
	return err
}
