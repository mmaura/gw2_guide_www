package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Compte vérifié : adresse mail, mot de passe, clé API chiffrée.
// Contrat : memoire/compte-utilisateur.md.

const (
	creation         = "signup"
	reinitialisation = "password_reset"
	dureeCreation    = 24 * time.Hour
	dureeReinit      = time.Hour
)

var (
	errIdentifiants = refusal{http.StatusForbidden, "invalid_credentials", "wrong email address or password"}
	errLien         = refusal{http.StatusForbidden, "invalid_link", "unknown, expired or already used link"}
	errDejaVerifie  = refusal{http.StatusConflict, "already_verified", "this account is already verified"}
	errAutreCompte  = refusal{http.StatusConflict, "different_account", "this key belongs to another Guild Wars 2 account"}
	errCourrielPris = refusal{http.StatusConflict, "email_taken", "this email address is already used by another account"}
	errCoffreVide   = refusal{http.StatusNotFound, "vault_empty", "no key is stored on the server"}
	errFerme        = refusal{http.StatusServiceUnavailable, "email_disabled", "this server does not send emails"}
)

var (
	// Plus strict que la norme : ni guillemets, ni espace, ni saut de ligne.
	formatCourriel = regexp.MustCompile("^[a-z0-9.!#$%&'*+/=?^_`{|}~-]{1,64}@([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
	// 12 octets d'IV, puis au moins l'étiquette de 16 octets.
	formatCoffre = regexp.MustCompile(`^v1\.[A-Za-z0-9_-]{16}\.[A-Za-z0-9_-]{22,400}$`)
)

func normaliser(courriel string) (string, bool) {
	courriel = strings.ToLower(strings.TrimSpace(courriel))
	return courriel, len(courriel) <= 254 && formatCourriel.MatchString(courriel)
}

func (a *API) lireCourriel(w http.ResponseWriter, texte string) (string, bool) {
	courriel, ok := normaliser(texte)
	if !ok {
		writeErrorCode(w, http.StatusBadRequest, "invalid_email", "invalid email address")
	}
	return courriel, ok
}

func exigerPreuve(w http.ResponseWriter, texte string) ([]byte, bool) {
	p, ok := lirePreuve(texte)
	if !ok {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "unreadable password proof")
	}
	return p, ok
}

// compte est une ligne de la table comptes, verrouillée.
type compte struct {
	ID                            int64
	GW2ID                         string
	Nom, Courriel, Preuve, Coffre *string
}

// verrouiller passe avant toute écriture sur un compte : deux demandes sur le
// même compte se suivent, et prennent leurs verrous dans le même ordre.
func verrouiller(ctx context.Context, tx pgx.Tx, id int64) (c compte, err error) {
	err = tx.QueryRow(ctx, "SELECT id, gw2_id, name, email, password_hash, vault FROM accounts WHERE id = $1 FOR UPDATE", id).
		Scan(&c.ID, &c.GW2ID, &c.Nom, &c.Courriel, &c.Preuve, &c.Coffre)
	return
}

// avecCompte verrouille le compte d'une session, puis relit celle-ci : fermée
// entre-temps par une autre demande, elle ne change plus rien.
func (a *API) avecCompte(ctx context.Context, j Token, faire func(pgx.Tx, compte) error) error {
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		c, err := verrouiller(ctx, tx, *j.Account)
		if err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM tokens WHERE id = $1 AND "+activeToken+")", j.ID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return errInvalidToken
		}
		return faire(tx, c)
	})
}

type sessionOuverte struct {
	Jeton       string   `json:"token"`
	ID          int64    `json:"id"`
	AccountName *string  `json:"account_name"`
	CompteID    string   `json:"account_id"`
	Verifie     bool     `json:"verified"`
	Portees     []string `json:"scopes"`
	ExpireLe    *string  `json:"expires_at"`
}

func (a *API) ouvrirSession(ctx context.Context, tx pgx.Tx, c compte) (sessionOuverte, error) {
	j, clair, err := createToken(ctx, tx, "password", &c.ID, "Site, avec le mot de passe", a.config.SiteDuration)
	return sessionOuverte{clair, j.ID, c.Nom, strconv.FormatInt(c.ID, 10), c.Preuve != nil, j.Scopes, formatDateOrNil(j.ExpiresAt)}, err
}

// fermerSessions ferme les sessions du site, sauf une. Les appareils restent.
func fermerSessions(ctx context.Context, tx pgx.Tx, compte, sauf int64) error {
	_, err := tx.Exec(ctx, "UPDATE tokens SET revoked_at = now() WHERE account_id = $1 AND id <> $2 AND kind = 'password' AND revoked_at IS NULL", compte, sauf)
	return err
}

// detacher refait d'un compte un compte non vérifié, sans aucun accès.
func detacher(ctx context.Context, tx pgx.Tx, id int64) error {
	for _, requete := range []string{
		"UPDATE accounts SET email = NULL, password_hash = NULL, vault = NULL, initial_password = false WHERE id = $1",
		"DELETE FROM email_links WHERE account_id = $1",
		"DELETE FROM account_guilds WHERE account_id = $1",
		"UPDATE tokens SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL",
	} {
		if _, err := tx.Exec(ctx, requete, id); err != nil {
			return err
		}
	}
	return nil
}

func (b *Database) detachByName(ctx context.Context, nom string) error {
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE name = $1 FOR UPDATE", nom).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("aucun compte de ce nom (attendu : Nom.1234)")
		} else if err != nil {
			return err
		}
		return detacher(ctx, tx, id)
	})
}

func (a *API) profile(w http.ResponseWriter, r *http.Request) {
	j := tokenFrom(r)
	p := struct {
		CompteID    string  `json:"account_id"`
		AccountName *string `json:"account_name"`
		Verifie     bool    `json:"verified"`
		Courriel    *string `json:"email"`
		Coffre      bool    `json:"vault"`
		Connexion   string  `json:"login_method"`
		Guildes     int     `json:"guild_count"`
		ExpireLe    string  `json:"membership_expires_at"`
	}{CompteID: strconv.FormatInt(*j.Account, 10), Connexion: j.Kind}
	err := a.db.QueryRow(r.Context(), "SELECT name, password_hash IS NOT NULL, email, vault IS NOT NULL FROM accounts WHERE id = $1", *j.Account).
		Scan(&p.AccountName, &p.Verifie, &p.Courriel, &p.Coffre)
	guildes, prouveesLe, errGuildes := a.guildsOf(r.Context(), a.db, *j.Account)
	if err := errors.Join(err, errGuildes); err != nil {
		a.internalError(w, r, err)
		return
	}
	p.Guildes, p.ExpireLe = len(guildes), date(prouveesLe.Add(membershipDuration))
	writeJSON(w, http.StatusOK, p)
}

// appartenance prouve de nouveau les guildes du compte connecté.
func (a *API) membership(w http.ResponseWriter, r *http.Request) {
	var q accountProof
	if !lireJSON(w, r, &q) {
		return
	}
	g, ok := a.prouver(w, r, q)
	if !ok {
		return
	}
	ctx := r.Context()
	err := a.avecCompte(ctx, tokenFrom(r), func(tx pgx.Tx, c compte) error {
		if c.GW2ID != g.ID {
			return errAutreCompte
		}
		if _, err := enregistrerCompte(ctx, tx, g); err != nil {
			return err
		}
		return a.saveGuilds(ctx, tx, c.ID, recordedGuilds(*g.Guilds))
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.profile(w, r)
}

// demanderCompte prouve un compte GW2, sans session, puis envoie le lien qui
// vérifie une adresse. La réponse part avant toute recherche de l'adresse : ni
// son contenu ni sa durée ne disent si elle est connue. Seule sa boîte aux
// lettres l'apprend.
func (a *API) requestAccount(w http.ResponseWriter, r *http.Request) {
	var q struct {
		accountProof
		Courriel string `json:"email"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	// Checked before the proof, which can be used only once.
	courriel, ok := a.lireCourriel(w, q.Courriel)
	if !ok {
		return
	}
	if !a.mailer.ouvert() {
		a.fail(w, r, errFerme)
		return
	}
	g, ok := a.prouver(w, r, q.accountProof)
	if !ok {
		return
	}
	id, err := a.registerUnverified(r.Context(), g)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.expedier(w, r, strconv.FormatInt(id, 10), courriel, func(ctx context.Context) (m message, err error) {
		lien := newSecret("")
		err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			c, err := verrouiller(ctx, tx, id)
			if err != nil {
				return err
			}
			if c.Preuve != nil {
				return errDejaVerifie
			}
			// Dans les deux cas : sinon, un ancien lien encore valable dirait
			// que la nouvelle adresse est connue.
			if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", c.ID); err != nil {
				return err
			}
			var prise bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE email = $1)", courriel).Scan(&prise); err != nil {
				return err
			}
			if prise {
				m = messagePris(a.config.SMTP.Site)
				return nil
			}
			m = messageCreation(a.lien(lien), c.Nom)
			return creerLien(ctx, tx, c.ID, creation, courriel, lien, dureeCreation)
		})
		return
	})
}

// registerUnverified stores a proven GW2 account and its guilds, if any. A blocked
// account is refused, even deleted since. A verified account is refused and left untouched: only its own session may change it.
func (a *API) registerUnverified(ctx context.Context, g gw2Account) (id int64, err error) {
	err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		var verified bool
		err := tx.QueryRow(ctx, "SELECT id, password_hash IS NOT NULL FROM accounts WHERE gw2_id = $1 FOR UPDATE", g.ID).Scan(&id, &verified)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := a.refuseBlocked(ctx, tx, g.ID); err != nil {
			return err
		}
		if verified {
			return errDejaVerifie
		}
		if id, err = enregistrerCompte(ctx, tx, g); err != nil {
			return err
		}
		return a.saveGuilds(ctx, tx, id, recordedGuilds(*g.Guilds))
	})
	return id, err
}

// oublier envoie le lien de réinitialisation, avec les mêmes précautions.
func (a *API) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Courriel string `json:"email"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	courriel, ok := a.lireCourriel(w, q.Courriel)
	if !ok {
		return
	}
	a.expedier(w, r, "", courriel, func(ctx context.Context) (m message, err error) {
		lien := newSecret("")
		err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			var id int64
			var gw2ID string
			var nom *string
			err := tx.QueryRow(ctx, "SELECT id, gw2_id, name FROM accounts WHERE email = $1 FOR UPDATE", courriel).Scan(&id, &gw2ID, &nom)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // adresse inconnue : aucun mail
			} else if err != nil {
				return err
			}
			if err := a.refuseBlocked(ctx, tx, gw2ID); err != nil {
				return err // no mail either
			}
			m = messageOubli(a.lien(lien), nom)
			return creerLien(ctx, tx, id, reinitialisation, courriel, lien, dureeReinit)
		})
		return
	})
}

func (a *API) lien(jeton string) string { return a.config.SMTP.Site + "/compte/#lien=" + jeton }

// creerLien annule le lien précédent du même compte.
func creerLien(ctx context.Context, tx pgx.Tx, compte int64, but, courriel, lien string, duree time.Duration) error {
	_, err := tx.Exec(ctx, `INSERT INTO email_links (account_id, secret_hash, purpose, email, expires_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (account_id) DO UPDATE SET secret_hash = excluded.secret_hash, purpose = excluded.purpose,
			email = excluded.email, expires_at = excluded.expires_at`,
		compte, hashSecret(lien), but, courriel, time.Now().Add(duree))
	return err
}

// expedier répond 202, puis prépare et envoie le mail en arrière-plan.
func (a *API) expedier(w http.ResponseWriter, r *http.Request, compte, courriel string, preparer func(context.Context) (message, error)) {
	if !a.mailer.ouvert() {
		a.fail(w, r, errFerme)
		return
	}
	if compte != "" && !a.allowRate(w, &a.accountEmailLimit, compte) || !a.allowRate(w, &a.emailLimit, courriel) {
		return
	}
	pris := a.mailer.confier(func(ctx context.Context) {
		m, err := preparer(ctx)
		if err == nil && m.sujet != "" {
			err = a.mailer.envoyer(ctx, courriel, m)
		}
		if err != nil && !errors.As(err, new(refusal)) {
			slog.Error("mail non envoyé", "erreur", err) // jamais l'adresse
		}
	})
	if !pris {
		w.Header().Set("Retry-After", "30")
		writeErrorCode(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"requested": true})
}

// apercuLien dit ce que fera un lien, sans le consommer.
func (a *API) previewEmailLink(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Jeton string `json:"token"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	var courriel, but string
	var nom *string
	err := a.db.QueryRow(r.Context(), `SELECT l.email, c.name, l.purpose FROM email_links l JOIN accounts c ON c.id = l.account_id
		WHERE l.secret_hash = $1 AND l.expires_at > now()`, hashSecret(q.Jeton)).Scan(&courriel, &nom, &but)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errLien
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": courriel, "account_name": nom, "purpose": but})
}

// confirmer consomme un lien et enregistre le mot de passe.
func (a *API) confirmEmailLink(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Jeton  string `json:"token"`
		Preuve string `json:"password_proof"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	preuve, ok := exigerPreuve(w, q.Preuve)
	if !ok {
		return
	}
	ctx := r.Context()
	// Lu d'abord : un lien inventé ne coûte pas de calcul, et le compte peut
	// être verrouillé avant le lien, comme partout ailleurs.
	var id int64
	err := a.db.QueryRow(ctx, "SELECT account_id FROM email_links WHERE secret_hash = $1 AND expires_at > now()", hashSecret(q.Jeton)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errLien
	}
	var nouvelle string
	if err == nil {
		nouvelle, err = a.proofs.empreindre(ctx, preuve)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var s sessionOuverte
	pris := false
	err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		c, err := verrouiller(ctx, tx, id)
		if err != nil {
			return err
		}
		var but, courriel string
		err = tx.QueryRow(ctx, "DELETE FROM email_links WHERE secret_hash = $1 AND expires_at > now() RETURNING purpose, email", hashSecret(q.Jeton)).Scan(&but, &courriel)
		if errors.Is(err, pgx.ErrNoRows) {
			return errLien
		} else if err != nil {
			return err
		}
		if err := a.refuseBlocked(ctx, tx, c.GW2ID); err != nil {
			return err
		}
		switch {
		case but == creation && c.Preuve == nil:
			// Un verrou par adresse plutôt qu'une erreur d'unicité : PostgreSQL
			// écrirait l'adresse dans son propre journal.
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, hashtext($2))", emailsLock, courriel); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE email = $1)", courriel).Scan(&pris); err != nil || pris {
				return err // pris : le lien est consommé quand même
			}
			_, err = tx.Exec(ctx, "UPDATE accounts SET email = $2, password_hash = $3 WHERE id = $1", id, courriel, nouvelle)
		case but == reinitialisation && c.Courriel != nil && *c.Courriel == courriel:
			// L'ancienne clé de chiffrement est perdue : le coffre ne sert plus.
			if _, err = tx.Exec(ctx, "UPDATE accounts SET password_hash = $2, vault = NULL, initial_password = false WHERE id = $1", id, nouvelle); err == nil {
				err = fermerSessions(ctx, tx, id, 0)
			}
		default:
			return errLien
		}
		if err != nil {
			return err
		}
		c.Preuve = &nouvelle
		s, err = a.ouvrirSession(ctx, tx, c)
		return err
	})
	if err == nil && pris {
		err = errCourrielPris
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

// entrer ouvre une session avec l'adresse et la preuve du mot de passe.
func (a *API) signIn(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Courriel string `json:"email"`
		Preuve   string `json:"password_proof"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	courriel, ok := a.lireCourriel(w, q.Courriel)
	if !ok {
		return
	}
	preuve, ok := exigerPreuve(w, q.Preuve)
	if !ok || !a.allowRate(w, &a.signinLimit, courriel) {
		return
	}
	ctx := r.Context()
	var id int64
	var connue string
	err := a.db.QueryRow(ctx, "SELECT id, password_hash FROM accounts WHERE email = $1", courriel).Scan(&id, &connue)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.internalError(w, r, err)
		return
	}
	bonne, err := a.proofs.verifier(ctx, preuve, connue)
	if err == nil && !bonne {
		err = errIdentifiants
	}
	var s sessionOuverte
	if err == nil {
		err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			c, err := verrouiller(ctx, tx, id)
			if err != nil {
				return err
			}
			if c.Preuve == nil || *c.Preuve != connue { // changé pendant le calcul
				return errIdentifiants
			}
			// Only told to who knows the password.
			if err := a.refuseBlocked(ctx, tx, c.GW2ID); err != nil {
				return err
			}
			s, err = a.ouvrirSession(ctx, tx, c)
			return err
		})
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

// apresPreuve redemande le mot de passe avant une action grave.
func (a *API) apresPreuve(w http.ResponseWriter, r *http.Request, texte string, faire func(pgx.Tx, compte) error) bool {
	j := tokenFrom(r)
	preuve, ok := exigerPreuve(w, texte)
	if !ok || !a.allowRate(w, &a.signinLimit, "compte "+strconv.FormatInt(*j.Account, 10)) {
		return false
	}
	ctx := r.Context()
	var connue *string
	err := a.db.QueryRow(ctx, "SELECT password_hash FROM accounts WHERE id = $1", *j.Account).Scan(&connue)
	if err == nil && connue == nil {
		err = errInvalidToken // compte supprimé entre-temps
	}
	if err == nil {
		var bonne bool
		if bonne, err = a.proofs.verifier(ctx, preuve, *connue); err == nil && !bonne {
			err = errIdentifiants
		}
	}
	if err == nil {
		err = a.avecCompte(ctx, j, func(tx pgx.Tx, c compte) error {
			if c.Preuve == nil || *c.Preuve != *connue {
				return errIdentifiants
			}
			return faire(tx, c)
		})
	}
	if err != nil {
		a.fail(w, r, err)
	}
	return err == nil
}

func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Preuve   string          `json:"password_proof"`
		Nouvelle string          `json:"new_password_proof"`
		Coffre   json.RawMessage `json:"vault"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	nouvelle, ok := exigerPreuve(w, q.Nouvelle)
	if !ok {
		return
	}
	// Le champ est obligatoire, même nul : un oubli effacerait la clé du joueur.
	var coffre *string
	if json.Unmarshal(q.Coffre, &coffre) != nil || coffre != nil && !formatCoffre.MatchString(*coffre) || len(bytes.TrimSpace(q.Coffre)) == 0 {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "vault expected, or null to erase it")
		return
	}
	ctx := r.Context()
	if a.apresPreuve(w, r, q.Preuve, func(tx pgx.Tx, c compte) error {
		empreinte, err := a.proofs.empreindre(ctx, nouvelle)
		if err != nil {
			return err
		}
		// Sending the initial password again does not make it a chosen one.
		if _, err := tx.Exec(ctx, "UPDATE accounts SET password_hash = $2, vault = $3, initial_password = initial_password AND $4 WHERE id = $1",
			c.ID, empreinte, coffre, q.Nouvelle == q.Preuve); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", c.ID); err != nil {
			return err
		}
		return fermerSessions(ctx, tx, c.ID, tokenFrom(r).ID)
	}) {
		writeJSON(w, http.StatusOK, map[string]bool{"changed": true})
	}
}

func (a *API) deleteAccount(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Preuve string `json:"password_proof"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	if a.apresPreuve(w, r, q.Preuve, func(tx pgx.Tx, c compte) error { return detacher(r.Context(), tx, c.ID) }) {
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	}
}

func (a *API) readVault(w http.ResponseWriter, r *http.Request) {
	var coffre *string
	err := a.db.QueryRow(r.Context(), "SELECT vault FROM accounts WHERE id = $1", *tokenFrom(r).Account).Scan(&coffre)
	if err == nil && coffre == nil {
		err = errCoffreVide
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"vault": *coffre})
}

func (a *API) writeVault(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Coffre string `json:"vault"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	if !formatCoffre.MatchString(q.Coffre) {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "unreadable vault")
		return
	}
	a.changerCoffre(w, r, &q.Coffre)
}

func (a *API) eraseVault(w http.ResponseWriter, r *http.Request) { a.changerCoffre(w, r, nil) }

func (a *API) changerCoffre(w http.ResponseWriter, r *http.Request, coffre *string) {
	err := a.avecCompte(r.Context(), tokenFrom(r), func(tx pgx.Tx, c compte) error {
		_, err := tx.Exec(r.Context(), "UPDATE accounts SET vault = $2 WHERE id = $1", c.ID, coffre)
		return err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stored": coffre != nil})
}
