package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Portées d'un jeton : ce qu'il permet de faire.
const (
	envoi   = "envoi"   // envoyer des logs et suivre les siens
	lecture = "lecture" // lire l'historique
	gestion = "gestion" // gérer son compte et associer un appareil
)

// Accès qui ne sont pas des portées, mais s'en déduisent.
const (
	session = "session" // toute session du site
	suivi   = "suivi"   // envoi ou lecture
)

// Genres de jeton et leurs portées.
var portees = map[string][]string{
	"admin":        {envoi, lecture}, // créé en ligne de commande, sans compte ni limite de guilde
	"cle":          {lecture},        // une clé volée ne donne ni les appareils, ni le profil
	"mot_de_passe": {lecture, envoi, gestion},
	"appareil":     {envoi},
}

type Jeton struct {
	ID       int64
	Genre    string
	Compte   *int64 // nul pour un jeton d'administration, et pour lui seul
	Verifie  bool   // compte vérifié, relu à chaque demande
	Portees  []string
	ExpireLe *time.Time
}

func (j Jeton) duSite() bool { return j.Genre == "cle" || j.Genre == "mot_de_passe" }

func (j Jeton) permet(acces string) bool {
	switch acces {
	case session:
		return j.duSite()
	case suivi:
		return slices.Contains(j.Portees, envoi) || slices.Contains(j.Portees, lecture)
	}
	return slices.Contains(j.Portees, acces)
}

type executeur interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// creerJeton rend le jeton en clair, une seule fois. Durée nulle : sans fin.
func creerJeton(ctx context.Context, e executeur, genre string, compte *int64, nom string, duree time.Duration) (j Jeton, clair string, err error) {
	if nom == "" {
		return j, "", errors.New("nom manquant")
	}
	clair = secret("gw2h_")
	j = Jeton{Genre: genre, Compte: compte, Portees: portees[genre]}
	if duree > 0 {
		fin := time.Now().Add(duree)
		j.ExpireLe = &fin
	}
	err = e.QueryRow(ctx, `INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		genre, compte, nom, j.Portees, empreinte(clair), j.ExpireLe).Scan(&j.ID)
	return j, clair, err
}

const jetonActif = "revoque_le IS NULL AND (expire_le IS NULL OR expire_le > now())"

func (b *Base) verifierJeton(ctx context.Context, clair string) (j Jeton, valide bool, err error) {
	err = b.QueryRow(ctx, `SELECT j.id, genre, compte_id, portees, expire_le, c.preuve IS NOT NULL
		FROM jetons j LEFT JOIN comptes c ON c.id = compte_id WHERE empreinte = $1 AND `+jetonActif,
		empreinte(clair)).Scan(&j.ID, &j.Genre, &j.Compte, &j.Portees, &j.ExpireLe, &j.Verifie)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, false, nil
	}
	if err == nil { // à l'heure près : une écriture par appel serait inutile
		_, err = b.Exec(ctx, "UPDATE jetons SET vu_le = now() WHERE id = $1 AND (vu_le IS NULL OR vu_le < now() - interval '1 hour')", j.ID)
	}
	return j, err == nil, err
}

func (b *Base) revoquerJeton(ctx context.Context, id int64) error {
	r, err := b.Exec(ctx, "UPDATE jetons SET revoque_le = now() WHERE id = $1 AND revoque_le IS NULL", id)
	if err == nil && r.RowsAffected() == 0 {
		err = fmt.Errorf("aucun jeton actif n° %d", id)
	}
	return err
}
