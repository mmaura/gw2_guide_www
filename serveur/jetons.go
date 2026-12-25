package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Portées d'un jeton : ce qu'il permet de faire.
const (
	envoi   = "envoi"   // envoyer des logs et suivre les siens
	lecture = "lecture" // lire l'historique
	gestion = "gestion" // gérer ses jetons et associer un appareil
)

// Genres de jeton et leurs portées.
var portees = map[string][]string{
	"admin":    {envoi, lecture}, // créé en ligne de commande, sans compte
	"site":     {envoi, lecture, gestion},
	"appareil": {envoi},
}

type Jeton struct {
	ID       int64
	Compte   *int64
	Portees  []string
	ExpireLe *time.Time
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
	j = Jeton{Compte: compte, Portees: portees[genre]}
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
	err = b.QueryRow(ctx, "SELECT id, compte_id, portees, expire_le FROM jetons WHERE empreinte = $1 AND "+jetonActif,
		empreinte(clair)).Scan(&j.ID, &j.Compte, &j.Portees, &j.ExpireLe)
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
