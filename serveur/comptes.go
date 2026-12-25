package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Connexion d'un joueur depuis le site et association de ses appareils.
// Contrat complet : memoire/historique.md.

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

func (a *API) guildeAdmise(guildes []string) bool {
	return slices.ContainsFunc(guildes, func(g string) bool { return slices.Contains(a.config.Guildes, strings.ToUpper(g)) })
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
		_, err = a.base.Exec(r.Context(), "INSERT INTO defis (empreinte, expire_le) VALUES ($1, $2)", empreinte(defi), expire)
	}
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"defi": defi, "permissions": []string{"account"}, "urls": urlsDefi(defi), "expire_le": date(expire)})
}

func (a *API) connexion(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Defi    string `json:"defi"`
		SousCle string `json:"sous_cle"`
	}
	if !a.ouverte(w) || !lireJSON(w, r, &q) {
		return
	}
	ctx := r.Context()
	refus := func() {
		erreurCode(w, http.StatusForbidden, "sous_cle", "sous-clé refusée : elle doit répondre au défi, avec la seule permission account")
	}
	if len(q.SousCle) > 4096 || !formatSousCle.MatchString(q.SousCle) {
		refus()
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
	c, err := a.gw2.verifier(ctx, q.SousCle, q.Defi, cree, expire)
	switch {
	case errors.Is(err, errSousCle):
		refus()
		return
	case errors.Is(err, errGW2):
		slog.Warn("API GW2", "erreur", err)
		erreurCode(w, http.StatusBadGateway, "gw2", errGW2.Error())
		return
	case err != nil:
		a.interne(w, r, err)
		return
	}
	if !a.guildeAdmise(*c.Guildes) {
		// Départ de la guilde constaté : ses accès s'arrêtent, appareils compris.
		if _, err := a.base.Exec(ctx, `UPDATE jetons SET revoque_le = now() WHERE revoque_le IS NULL
			AND compte_id = (SELECT id FROM comptes WHERE gw2_id = $1)`, c.ID); err != nil {
			a.interne(w, r, err)
			return
		}
		erreurCode(w, http.StatusForbidden, "guilde", "ce compte n'est pas membre de la guilde")
		return
	}
	var j Jeton
	var clair string
	err = pgx.BeginFunc(ctx, a.base, func(tx pgx.Tx) error {
		// Un nom libéré par un changement de nom peut être repris par un autre.
		if _, err := tx.Exec(ctx, "UPDATE comptes SET nom = NULL WHERE nom = $1 AND gw2_id <> $2", c.Nom, c.ID); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO comptes (gw2_id, nom, verifie_le) VALUES ($1, $2, now())
			ON CONFLICT (gw2_id) DO UPDATE SET nom = excluded.nom, verifie_le = now() RETURNING id`, c.ID, c.Nom).Scan(&id); err != nil {
			return err
		}
		// Appartenance vérifiée : les appareils encore actifs sont prolongés.
		if _, err := tx.Exec(ctx, "UPDATE jetons SET expire_le = $2 WHERE compte_id = $1 AND genre = 'appareil' AND "+jetonActif,
			id, time.Now().Add(a.config.DureeAppareil)); err != nil {
			return err
		}
		var err error
		j, clair, err = creerJeton(ctx, tx, "site", &id, "Site web", a.config.DureeSite)
		return err
	})
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusCreated, map[string]any{"jeton": clair, "id": j.ID, "compte": c.Nom, "portees": j.Portees, "expire_le": dateOuNul(j.ExpireLe)})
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

func (a *API) jetons(w http.ResponseWriter, r *http.Request) {
	j := jetonDe(r)
	liste, err := lister(r.Context(), a.base, func(l ligne) (v jetonAffiche, err error) {
		var cree time.Time
		var expire, vu *time.Time
		err = l.Scan(&v.ID, &v.Genre, &v.Nom, &cree, &expire, &vu)
		v.CreeLe, v.ExpireLe, v.VuLe, v.Actuel = date(cree), dateOuNul(expire), dateOuNul(vu), v.ID == j.ID
		return
	}, "SELECT id, genre, nom, cree_le, expire_le, vu_le FROM jetons WHERE compte_id = $1 AND "+jetonActif+" ORDER BY id", j.Compte)
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"jetons": liste})
}

func (a *API) revoquer(w http.ResponseWriter, r *http.Request) {
	res, err := a.base.Exec(r.Context(), "UPDATE jetons SET revoque_le = now() WHERE id = $1 AND compte_id = $2 AND revoque_le IS NULL",
		identifiant(r), jetonDe(r).Compte)
	if err != nil {
		a.interne(w, r, err)
	} else if res.RowsAffected() == 0 {
		erreurCode(w, http.StatusNotFound, "inconnu", "appareil inconnu ou déjà révoqué")
	} else {
		repondre(w, http.StatusOK, map[string]bool{"revoque": true})
	}
}

func (a *API) associer(w http.ResponseWriter, r *http.Request) {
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
