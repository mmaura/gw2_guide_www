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
	enAttente = "pending"
	enCours   = "processing"
	termine   = "done"
	echec     = "failed"
)

// Verrous consultatifs de PostgreSQL utilisés par ce programme.
const (
	verrouMigration = 7461001
	verrouCombats   = 7461002 // avec l'identifiant du boss en second
	verrouCourriels = 7461003 // avec une empreinte de l'adresse en second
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
`, `
-- Compte vérifié : adresse et preuve vont toujours ensemble.
ALTER TABLE comptes
	ADD courriel text UNIQUE,  -- normalisée
	ADD preuve text,           -- empreinte Argon2id
	ADD coffre text,           -- clé API chiffrée par le navigateur, illisible ici
	ADD CHECK ((courriel IS NULL) = (preuve IS NULL)),
	ADD CHECK (coffre IS NULL OR courriel IS NOT NULL);
-- Guildes admises du compte, prouvées à la date comptes.verifie_le.
CREATE TABLE compte_guildes (
	compte_id bigint NOT NULL REFERENCES comptes (id),
	guilde_id text NOT NULL,   -- en majuscules
	PRIMARY KEY (compte_id, guilde_id)
);
CREATE TABLE liens (
	compte_id bigint PRIMARY KEY REFERENCES comptes (id), -- un seul lien par compte
	empreinte text NOT NULL UNIQUE,
	but text NOT NULL CHECK (but IN ('creation', 'reinitialisation')),
	courriel text NOT NULL,
	expire_le timestamptz NOT NULL
);
-- Guildes admises de l'expéditeur au moment de l'envoi. Elles gardent le combat
-- s'il part ensuite. Un log envoyé par deux membres peut en avoir plusieurs.
CREATE TABLE log_guildes (
	log_id bigint NOT NULL REFERENCES logs (id) ON DELETE CASCADE,
	guilde_id text NOT NULL,   -- en majuscules
	PRIMARY KEY (log_id, guilde_id)
);
-- Les droits changent : chacun se connecte et associe ses appareils de nouveau.
DELETE FROM codes;
UPDATE jetons SET revoque_le = now() WHERE genre <> 'admin' AND revoque_le IS NULL;
ALTER TABLE jetons DROP CONSTRAINT jetons_genre_check;
UPDATE jetons SET genre = 'cle' WHERE genre = 'site';
ALTER TABLE jetons ADD CONSTRAINT jetons_genre_check CHECK (genre IN ('admin', 'cle', 'mot_de_passe', 'appareil'));
`, `
-- Guilde de chaque joueur, telle qu'Elite Insights la donne : { compte: guilde }.
-- NULL avant la conversion. Gardée pour un second expéditeur, ou une autre règle.
ALTER TABLE logs ADD portees jsonb;
CREATE TABLE envois (
	log_id bigint NOT NULL REFERENCES logs (id) ON DELETE CASCADE,
	compte_id bigint NOT NULL REFERENCES comptes (id),
	nom text,                  -- nom de compte à l'envoi
	guildes text[] NOT NULL,   -- guildes admises, prouvées à l'envoi
	guilde_id text,            -- guilde de cet envoi ; NULL avant la conversion ou à classer
	PRIMARY KEY (log_id, compte_id)
);
CREATE INDEX envois_sans_guilde ON envois (compte_id) WHERE guilde_id IS NULL;
INSERT INTO envois (log_id, compte_id, nom, guildes)
	SELECT l.id, c.id, c.nom, ARRAY(SELECT guilde_id FROM log_guildes WHERE log_id = l.id)
	FROM logs l JOIN jetons j ON j.id = l.jeton_id JOIN comptes c ON c.id = j.compte_id;
DROP TABLE log_guildes;
-- Une nouvelle conversion lit les guildes portées.
UPDATE logs SET etat = 'en_attente', essais = 0, prochain_essai = now() WHERE etat = 'termine';
UPDATE jetons SET expire_le = least(expire_le, now() + interval '30 days') WHERE genre = 'appareil' AND revoque_le IS NULL;
`, `
-- Admin tokens no longer exist. Rows stay, since logs.jeton_id refers to them.
UPDATE jetons SET revoque_le = now() WHERE genre = 'admin' AND revoque_le IS NULL;
`, `
-- An API key no longer opens a session, and 'gestion' now covers reading.
-- Rows stay, since logs.jeton_id refers to them.
UPDATE jetons SET revoque_le = now() WHERE genre = 'cle' AND revoque_le IS NULL;
UPDATE jetons SET portees = array_remove(portees, 'lecture') WHERE 'lecture' = ANY (portees);
`, `
-- True while the password is the random one written to the server log.
ALTER TABLE comptes
	ADD initial_password boolean NOT NULL DEFAULT false,
	ADD CHECK (NOT initial_password OR preuve IS NOT NULL);
`, `
-- Values exposed by the API are now in English. Every token stays valid.
ALTER TABLE jetons DROP CONSTRAINT jetons_genre_check;
UPDATE jetons SET
	genre = CASE genre WHEN 'cle' THEN 'api_key' WHEN 'mot_de_passe' THEN 'password' WHEN 'appareil' THEN 'device' ELSE genre END,
	portees = array_replace(array_replace(portees, 'envoi', 'upload'), 'gestion', 'manage');
ALTER TABLE jetons ADD CONSTRAINT jetons_genre_check CHECK (genre IN ('admin', 'api_key', 'password', 'device'));
ALTER TABLE liens DROP CONSTRAINT liens_but_check;
UPDATE liens SET but = CASE but WHEN 'creation' THEN 'signup' WHEN 'reinitialisation' THEN 'password_reset' ELSE but END;
ALTER TABLE liens ADD CONSTRAINT liens_but_check CHECK (but IN ('signup', 'password_reset'));
`, `
-- Log states and the JSON targets of a fight, both exposed by the API, are now in English.
ALTER TABLE logs DROP CONSTRAINT logs_etat_check;
DROP INDEX logs_file;
UPDATE logs SET etat = CASE etat WHEN 'en_attente' THEN 'pending' WHEN 'en_cours' THEN 'processing'
	WHEN 'termine' THEN 'done' WHEN 'echec' THEN 'failed' ELSE etat END;
ALTER TABLE logs ALTER etat SET DEFAULT 'pending';
ALTER TABLE logs ADD CONSTRAINT logs_etat_check CHECK (etat IN ('pending', 'processing', 'done', 'failed'));
CREATE INDEX logs_file ON logs (id) WHERE etat IN ('pending', 'processing');
UPDATE combats SET cibles = (
	SELECT jsonb_agg(jsonb_build_object('id', c -> 'id', 'name', c -> 'nom', 'health_left', c -> 'vie_restante') ORDER BY n)
	FROM jsonb_array_elements(cibles) WITH ORDINALITY AS t (c, n)
) WHERE jsonb_typeof(cibles) = 'array' AND cibles <> '[]';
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
