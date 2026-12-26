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
	envoi   = "upload" // envoyer des logs et suivre les siens
	gestion = "manage" // session du site : lire l'historique, gérer son compte, associer un appareil
)

// Genres de jeton et leurs portées. Old "api_key" rows remain, all revoked.
var portees = map[string][]string{
	"password": {envoi, gestion},
	"device":   {envoi},
}

type Jeton struct {
	ID       int64
	Genre    string
	Compte   *int64 // never nil for an active token
	Verifie  bool   // compte vérifié, relu à chaque demande
	Portees  []string
	ExpireLe *time.Time
}

func (j Jeton) duSite() bool { return j.Genre == "password" }

func (j Jeton) permet(portee string) bool { return slices.Contains(j.Portees, portee) }

type executeur interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// creerJeton rend le jeton en clair, une seule fois.
func creerJeton(ctx context.Context, e executeur, genre string, compte *int64, nom string, duree time.Duration) (j Jeton, clair string, err error) {
	if nom == "" {
		return j, "", errors.New("nom manquant")
	}
	clair = secret("gw2h_")
	fin := time.Now().Add(duree)
	j = Jeton{Genre: genre, Compte: compte, Portees: portees[genre], ExpireLe: &fin}
	err = e.QueryRow(ctx, `INSERT INTO tokens (kind, account_id, name, scopes, secret_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		genre, compte, nom, j.Portees, empreinte(clair), j.ExpireLe).Scan(&j.ID)
	return j, clair, err
}

const jetonActif = "revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())"

func (b *Base) verifierJeton(ctx context.Context, clair string) (j Jeton, valide bool, err error) {
	err = b.QueryRow(ctx, `SELECT j.id, kind, account_id, scopes, expires_at, c.password_hash IS NOT NULL
		FROM tokens j LEFT JOIN accounts c ON c.id = account_id WHERE secret_hash = $1 AND `+jetonActif,
		empreinte(clair)).Scan(&j.ID, &j.Genre, &j.Compte, &j.Portees, &j.ExpireLe, &j.Verifie)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, false, nil
	}
	if err == nil { // à l'heure près : une écriture par appel serait inutile
		_, err = b.Exec(ctx, "UPDATE tokens SET last_seen_at = now() WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < now() - interval '1 hour')", j.ID)
	}
	return j, err == nil, err
}

func (b *Base) revoquerJeton(ctx context.Context, id int64) error {
	r, err := b.Exec(ctx, "UPDATE tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL", id)
	if err == nil && r.RowsAffected() == 0 {
		err = fmt.Errorf("aucun jeton actif n° %d", id)
	}
	return err
}
