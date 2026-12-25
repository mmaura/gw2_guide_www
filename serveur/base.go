package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// États d'un log.
const (
	enAttente = "en_attente"
	enCours   = "en_cours"
	termine   = "termine"
	echec     = "echec"
)

// Verrous consultatifs de PostgreSQL utilisés par ce programme.
const (
	verrouMigration = 7461001
	verrouCombats   = 7461002 // avec l'identifiant du boss en second
)

// migrations : une entrée par version du schéma. Ne jamais modifier une
// entrée publiée, en ajouter une.
var migrations = []string{`
CREATE TABLE comptes (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	gw2_id text NOT NULL UNIQUE,  -- identifiant permanent donné par ArenaNet
	nom text UNIQUE,              -- peut changer ; NULL si repris par un autre compte
	verifie_le timestamptz NOT NULL
);
CREATE TABLE jetons (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	genre text NOT NULL CHECK (genre IN ('admin', 'site', 'appareil')),
	compte_id bigint REFERENCES comptes (id),
	nom text NOT NULL,
	portees text[] NOT NULL,
	empreinte text NOT NULL UNIQUE,
	cree_le timestamptz NOT NULL DEFAULT now(),
	expire_le timestamptz,
	vu_le timestamptz,
	revoque_le timestamptz,
	CHECK (genre = 'admin' OR (compte_id IS NOT NULL AND expire_le IS NOT NULL))
);
CREATE INDEX jetons_compte ON jetons (compte_id);
CREATE TABLE defis (
	empreinte text PRIMARY KEY,
	cree_le timestamptz NOT NULL DEFAULT now(),
	expire_le timestamptz NOT NULL
);
CREATE TABLE codes (
	empreinte text PRIMARY KEY,
	jeton_id bigint NOT NULL REFERENCES jetons (id), -- jeton du site qui l'a demandé
	expire_le timestamptz NOT NULL
);
CREATE TABLE combats (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	boss_id integer NOT NULL,
	boss_nom text NOT NULL,
	resultat text NOT NULL CHECK (resultat IN ('down', 'try')),
	cm boolean NOT NULL,
	cm_legendaire boolean NOT NULL,
	echelle integer NOT NULL,
	debut timestamptz NOT NULL,
	duree_ms bigint NOT NULL,
	vie_restante double precision,
	cibles jsonb NOT NULL,
	comptes text NOT NULL,
	log_id bigint NOT NULL
);
CREATE INDEX combats_debut ON combats (debut DESC, id DESC);
CREATE INDEX combats_boss ON combats (boss_id, debut);
CREATE TABLE joueurs (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	combat_id bigint NOT NULL REFERENCES combats (id) ON DELETE CASCADE,
	compte text NOT NULL,
	personnage text NOT NULL,
	specialisation text NOT NULL,
	groupe integer NOT NULL
);
CREATE INDEX joueurs_combat ON joueurs (combat_id);
CREATE TABLE logs (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	sha256 text NOT NULL UNIQUE,
	chemin text NOT NULL,         -- relatif au dossier des données
	chemin_json text,
	taille bigint NOT NULL,
	jeton_id bigint NOT NULL REFERENCES jetons (id),
	recu_le timestamptz NOT NULL DEFAULT now(),
	etat text NOT NULL DEFAULT 'en_attente' CHECK (etat IN ('en_attente', 'en_cours', 'termine', 'echec')),
	essais integer NOT NULL DEFAULT 0,
	prochain_essai timestamptz NOT NULL DEFAULT now(),
	bail text,                    -- exemplaire du serveur qui convertit ce log
	bail_fin timestamptz,
	erreur text NOT NULL DEFAULT '',
	version_ei text NOT NULL DEFAULT '',
	combat_id bigint REFERENCES combats (id)
);
CREATE INDEX logs_file ON logs (id) WHERE etat IN ('en_attente', 'en_cours');
CREATE INDEX logs_combat ON logs (combat_id);
`}

type Base struct {
	*pgxpool.Pool
	dossier string
}

// ouvrirBase attend la base jusqu'à une minute : elle peut démarrer après nous.
func ouvrirBase(ctx context.Context, url, dossier string) (*Base, error) {
	for _, d := range []string{"logs", "json", "tmp"} {
		if err := os.MkdirAll(filepath.Join(dossier, d), 0o700); err != nil {
			return nil, err
		}
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		// L'erreur d'origine reprend l'adresse : elle n'est pas affichée.
		return nil, errors.New("adresse de la base PostgreSQL illisible")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.New("connexion à PostgreSQL impossible")
	}
	b := &Base{pool, dossier}
	limite := time.Now().Add(time.Minute)
	for {
		if err = b.Ping(ctx); err == nil {
			break
		}
		if ctx.Err() != nil || time.Now().After(limite) {
			pool.Close()
			return nil, fmt.Errorf("PostgreSQL ne répond pas : %w", err)
		}
		slog.Warn("PostgreSQL ne répond pas encore")
		time.Sleep(time.Second)
	}
	if err := pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error { return migrer(ctx, tx) }); err != nil {
		pool.Close()
		return nil, err
	}
	return b, nil
}

func migrer(ctx context.Context, tx pgx.Tx) error {
	// Un seul exemplaire du serveur migre à la fois.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", verrouMigration); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"); err != nil {
		return err
	}
	var version int
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM migrations").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("base en version %d, plus récente que ce programme", version)
	}
	for ; version < len(migrations); version++ {
		if _, err := tx.Exec(ctx, migrations[version]); err != nil {
			return fmt.Errorf("migration %d : %w", version+1, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO migrations (version) VALUES ($1)", version+1); err != nil {
			return err
		}
	}
	return nil
}

func date(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func dateOuNul(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

// secret rend une valeur aléatoire de 256 bits. La base n'en garde que
// l'empreinte : il n'y a rien à deviner, une empreinte simple suffit.
func secret(prefixe string) string {
	alea := make([]byte, 32)
	rand.Read(alea)
	return prefixe + base64.RawURLEncoding.EncodeToString(alea)
}

func empreinte(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// Fichiers. Leur nom vient de l'empreinte du contenu, jamais du client. La
// base garde leur chemin relatif, ce qui permet de déplacer le dossier.

func cheminLog(sha, extension string) string { return filepath.Join("logs", sha[:2], sha+extension) }

func cheminJSON(sha string) string { return filepath.Join("json", sha[:2], sha+".json.gz") }

func (b *Base) absolu(chemin string) string { return filepath.Join(b.dossier, chemin) }

// ranger déplace un fichier terminé à sa place définitive.
func (b *Base) ranger(source, chemin string) error {
	destination := b.absolu(chemin)
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	return os.Rename(source, destination)
}
