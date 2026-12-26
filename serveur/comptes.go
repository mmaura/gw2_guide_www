package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Connexion d'un joueur depuis le site et association de ses appareils.
// Contrats : memoire/historique.md, memoire/programme-pc.md et memoire/compte-utilisateur.md.

const (
	dureeDefi = 5 * time.Minute
	dureeCode = 2 * time.Minute
)

func lireJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		erreurCode(w, http.StatusBadRequest, "requete", "JSON attendu illisible ou incomplet")
		return false
	}
	return true
}

func (a *API) ouverte(w http.ResponseWriter) bool {
	if len(a.config.Guildes) == 0 {
		erreurCode(w, http.StatusForbidden, "fermee", "la connexion par le site n'est pas ouverte")
		return false
	}
	return true
}

// defi donne au navigateur de quoi fabriquer une sous-clé valable ici, une
// seule fois et quelques minutes.
func (a *API) defi(w http.ResponseWriter, r *http.Request) {
	if !a.ouverte(w) {
		return
	}
	defi := secret("")
	// À la seconde : c'est la précision des dates d'une sous-clé.
	expire := time.Now().Add(dureeDefi).Truncate(time.Second)
	_, err := a.base.Exec(r.Context(), "DELETE FROM defis WHERE expire_le < now()")
	if err == nil {
		// Les adresses jamais confirmées ne restent pas en base.
		_, err = a.base.Exec(r.Context(), "DELETE FROM liens WHERE expire_le < now()")
	}
	if err == nil {
		_, err = a.base.Exec(r.Context(), "INSERT INTO defis (empreinte, expire_le) VALUES ($1, $2)", empreinte(defi), expire)
	}
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"defi": defi, "permissions": []string{"account"}, "urls": urlsDefi(defi), "expire_le": date(expire)})
}

// prouver contrôle la sous-clé reçue et rend le compte GW2 du joueur. En cas de
// refus, la réponse est déjà faite.
func (a *API) prouver(w http.ResponseWriter, r *http.Request) (c compteGW2, ok bool) {
	var q struct {
		Defi    string `json:"defi"`
		SousCle string `json:"sous_cle"`
	}
	if !a.ouverte(w) || !lireJSON(w, r, &q) {
		return
	}
	ctx := r.Context()
	refuser := func() {
		erreurCode(w, http.StatusForbidden, "sous_cle", "sous-clé refusée : elle doit répondre au défi, avec la seule permission account")
	}
	if len(q.SousCle) > 4096 || !formatSousCle.MatchString(q.SousCle) {
		refuser()
		return
	}
	// Le défi est consommé avant tout appel : il ne sert qu'une fois, même si
	// deux exemplaires du serveur le reçoivent en même temps.
	var cree, expire time.Time
	err := a.base.QueryRow(ctx, "DELETE FROM defis WHERE empreinte = $1 RETURNING cree_le, expire_le", empreinte(q.Defi)).Scan(&cree, &expire)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && time.Now().After(expire) {
		erreurCode(w, http.StatusForbidden, "defi", "défi inconnu, expiré ou déjà utilisé")
		return
	} else if err != nil {
		a.interne(w, r, err)
		return
	}
	if !a.permis(w, &a.limiteGW2, "") {
		return
	}
	c, err = a.gw2.verifier(ctx, q.SousCle, q.Defi, cree, expire)
	switch {
	case errors.Is(err, errSousCle):
		refuser()
	case errors.Is(err, errGW2):
		slog.Warn("API GW2", "erreur", err)
		erreurCode(w, http.StatusBadGateway, "gw2", errGW2.Error())
	case err != nil:
		a.interne(w, r, err)
	}
	return c, err == nil
}

// enregistrerCompte crée le compte ou met à jour son nom.
func enregistrerCompte(ctx context.Context, tx pgx.Tx, c compteGW2) (id int64, err error) {
	// Un nom libéré par un changement de nom peut être repris par un autre.
	if _, err = tx.Exec(ctx, "UPDATE comptes SET nom = NULL WHERE nom = $1 AND gw2_id <> $2", c.Nom, c.ID); err != nil {
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO comptes (gw2_id, nom, verifie_le) VALUES ($1, $2, now())
		ON CONFLICT (gw2_id) DO UPDATE SET nom = excluded.nom RETURNING id`, c.ID, c.Nom).Scan(&id)
	return
}

func (a *API) connexion(w http.ResponseWriter, r *http.Request) {
	g, ok := a.prouver(w, r)
	if !ok {
		return
	}
	ctx, guildes := r.Context(), a.admises(*g.Guildes)
	var s sessionOuverte
	err := pgx.BeginFunc(ctx, a.base, func(tx pgx.Tx) error {
		if len(guildes) == 0 {
			// Départ constaté pour un compte connu ; un inconnu n'est pas enregistré.
			var id int64
			err := tx.QueryRow(ctx, "SELECT id FROM comptes WHERE gw2_id = $1 FOR UPDATE", g.ID).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			} else if err != nil {
				return err
			}
			return a.enregistrerGuildes(ctx, tx, id, nil)
		}
		id, err := enregistrerCompte(ctx, tx, g)
		if err != nil {
			return err
		}
		if err := a.enregistrerGuildes(ctx, tx, id, guildes); err != nil {
			return err
		}
		c, err := verrouiller(ctx, tx, id)
		if err != nil {
			return err
		}
		s, err = a.ouvrirSession(ctx, tx, "cle", c)
		return err
	})
	if err == nil && len(guildes) == 0 {
		err = errGuilde
	}
	if err != nil {
		a.echec(w, r, err)
		return
	}
	repondre(w, http.StatusCreated, s)
}

type jetonAffiche struct {
	ID       int64   `json:"id"`
	Genre    string  `json:"genre"`
	Nom      string  `json:"nom"`
	CreeLe   string  `json:"cree_le"`
	ExpireLe *string `json:"expire_le"`
	VuLe     *string `json:"vu_le"`
	Actuel   bool    `json:"actuel"`
}

// jetons et revoquer : une session par clé ne voit et ne ferme qu'elle-même.
func (a *API) jetons(w http.ResponseWriter, r *http.Request) {
	j := jetonDe(r)
	liste, err := lister(r.Context(), a.base, func(l ligne) (v jetonAffiche, err error) {
		var cree time.Time
		var expire, vu *time.Time
		err = l.Scan(&v.ID, &v.Genre, &v.Nom, &cree, &expire, &vu)
		v.CreeLe, v.ExpireLe, v.VuLe, v.Actuel = date(cree), dateOuNul(expire), dateOuNul(vu), v.ID == j.ID
		return
	}, `SELECT id, CASE WHEN genre = 'appareil' THEN genre ELSE 'site' END, nom, cree_le, expire_le, vu_le
		FROM jetons WHERE compte_id = $1 AND ($2 OR id = $3) AND `+jetonActif+" ORDER BY id", j.Compte, j.permet(gestion), j.ID)
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"jetons": liste})
}

func (a *API) revoquer(w http.ResponseWriter, r *http.Request) {
	j := jetonDe(r)
	res, err := a.base.Exec(r.Context(), "UPDATE jetons SET revoque_le = now() WHERE id = $1 AND compte_id = $2 AND ($3 OR id = $4) AND revoque_le IS NULL",
		identifiant(r), j.Compte, j.permet(gestion), j.ID)
	if err != nil {
		a.interne(w, r, err)
	} else if res.RowsAffected() == 0 {
		erreurCode(w, http.StatusNotFound, "inconnu", "appareil inconnu ou déjà révoqué")
	} else {
		repondre(w, http.StatusOK, map[string]bool{"revoque": true})
	}
}

func (a *API) associer(w http.ResponseWriter, r *http.Request) {
	// Sans guilde admise, l'appareil ne pourrait rien envoyer.
	if err := a.peutEnvoyer(r.Context(), jetonDe(r)); err != nil {
		a.echec(w, r, err)
		return
	}
	code := secret("")
	expire := time.Now().Add(dureeCode)
	_, err := a.base.Exec(r.Context(), "DELETE FROM codes WHERE expire_le < now()")
	if err == nil {
		_, err = a.base.Exec(r.Context(), "INSERT INTO codes (empreinte, jeton_id, expire_le) VALUES ($1, $2, $3)", empreinte(code), jetonDe(r).ID, expire)
	}
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusCreated, map[string]string{"code": code, "expire_le": date(expire)})
}

func codeRefuse(w http.ResponseWriter) {
	erreurCode(w, http.StatusForbidden, "code", "code inconnu, expiré ou déjà utilisé")
}

// apercu dit à quel compte mène un code, sans le consommer.
func (a *API) apercu(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code string `json:"code"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	var nom *string
	var expire time.Time
	err := a.base.QueryRow(r.Context(), `SELECT c.nom, codes.expire_le FROM codes
		JOIN jetons j ON j.id = codes.jeton_id AND j.revoque_le IS NULL AND j.expire_le > now()
		JOIN comptes c ON c.id = j.compte_id
		WHERE codes.empreinte = $1 AND codes.expire_le > now()`, empreinte(q.Code)).Scan(&nom, &expire)
	if errors.Is(err, pgx.ErrNoRows) {
		codeRefuse(w)
	} else if err != nil {
		a.interne(w, r, err)
	} else {
		repondre(w, http.StatusOK, map[string]any{"compte": nom, "expire_le": date(expire)})
	}
}

func (a *API) echanger(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code     string `json:"code"`
		Appareil string `json:"appareil"`
	}
	if !lireJSON(w, r, &q) {
		return
	}
	q.Appareil = strings.TrimSpace(q.Appareil)
	if n := utf8.RuneCountInString(q.Appareil); n < 1 || n > 60 || strings.ContainsFunc(q.Appareil, func(c rune) bool { return !unicode.IsPrint(c) }) {
		erreurCode(w, http.StatusBadRequest, "appareil", "nom d'appareil attendu, 60 caractères au plus")
		return
	}
	ctx := r.Context()
	var j Jeton
	var clair string
	var nom *string
	err := pgx.BeginFunc(ctx, a.base, func(tx pgx.Tx) error {
		var compte int64
		// DELETE … RETURNING : un seul échange peut réussir.
		if err := tx.QueryRow(ctx, `WITH pris AS (DELETE FROM codes WHERE empreinte = $1 AND expire_le > now() RETURNING jeton_id)
			SELECT c.id, c.nom FROM pris
			JOIN jetons j ON j.id = pris.jeton_id AND j.revoque_le IS NULL AND j.expire_le > now()
			JOIN comptes c ON c.id = j.compte_id`, empreinte(q.Code)).Scan(&compte, &nom); err != nil {
			return err
		}
		var err error
		j, clair, err = creerJeton(ctx, tx, "appareil", &compte, q.Appareil, a.config.DureeAppareil)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		codeRefuse(w)
		return
	} else if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusCreated, map[string]any{"jeton": clair, "id": j.ID, "compte": nom, "portees": j.Portees, "expire_le": dateOuNul(j.ExpireLe)})
}
