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

// States of a log.
const (
	statusPending    = "pending"
	statusProcessing = "processing"
	statusDone       = "done"
	statusFailed     = "failed"
)

// PostgreSQL advisory locks used by this program.
const (
	migrationLock = 7461001
	fightsLock    = 7461002 // with the boss identifier as the second one
	emailsLock    = 7461003 // with a hash of the address as the second one
	queueLock     = 7461004 // counting the queue, then adding a log to it
	turnLock      = 7461005 // choosing the next log to convert
)

// migrations: one entry per version of the schema. Never modify a
// published entry, add one.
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
`, `
-- Every table, column, constraint, index and sequence gets its English name. Nothing is copied:
-- the conditions of the CHECK constraints and of the partial indexes follow the columns by themselves.
ALTER TABLE comptes RENAME TO accounts;
ALTER TABLE accounts RENAME nom TO name;
ALTER TABLE accounts RENAME verifie_le TO membership_verified_at;
ALTER TABLE accounts RENAME courriel TO email;
ALTER TABLE accounts RENAME preuve TO password_hash;
ALTER TABLE accounts RENAME coffre TO vault;
ALTER TABLE jetons RENAME TO tokens;
ALTER TABLE tokens RENAME genre TO kind;
ALTER TABLE tokens RENAME compte_id TO account_id;
ALTER TABLE tokens RENAME nom TO name;
ALTER TABLE tokens RENAME portees TO scopes;
ALTER TABLE tokens RENAME empreinte TO secret_hash;
ALTER TABLE tokens RENAME cree_le TO created_at;
ALTER TABLE tokens RENAME expire_le TO expires_at;
ALTER TABLE tokens RENAME vu_le TO last_seen_at;
ALTER TABLE tokens RENAME revoque_le TO revoked_at;
ALTER TABLE defis RENAME TO challenges;
ALTER TABLE challenges RENAME empreinte TO secret_hash;
ALTER TABLE challenges RENAME cree_le TO created_at;
ALTER TABLE challenges RENAME expire_le TO expires_at;
ALTER TABLE codes RENAME TO pairing_codes;
ALTER TABLE pairing_codes RENAME empreinte TO secret_hash;
ALTER TABLE pairing_codes RENAME jeton_id TO token_id;
ALTER TABLE pairing_codes RENAME expire_le TO expires_at;
ALTER TABLE combats RENAME TO fights;
ALTER TABLE fights RENAME boss_nom TO boss_name;
ALTER TABLE fights RENAME resultat TO result;
ALTER TABLE fights RENAME cm_legendaire TO legendary_cm;
ALTER TABLE fights RENAME echelle TO fractal_scale;
ALTER TABLE fights RENAME debut TO started_at;
ALTER TABLE fights RENAME duree_ms TO duration_ms;
ALTER TABLE fights RENAME vie_restante TO health_left;
ALTER TABLE fights RENAME cibles TO targets;
ALTER TABLE fights RENAME comptes TO account_names;
ALTER TABLE joueurs RENAME TO players;
ALTER TABLE players RENAME combat_id TO fight_id;
ALTER TABLE players RENAME compte TO account_name;
ALTER TABLE players RENAME personnage TO character_name;
ALTER TABLE players RENAME specialisation TO specialization;
ALTER TABLE players RENAME groupe TO subgroup;
ALTER TABLE logs RENAME chemin TO path;
ALTER TABLE logs RENAME chemin_json TO json_path;
ALTER TABLE logs RENAME taille TO size_bytes;
ALTER TABLE logs RENAME jeton_id TO token_id;
ALTER TABLE logs RENAME recu_le TO received_at;
ALTER TABLE logs RENAME etat TO status;
ALTER TABLE logs RENAME essais TO attempts;
ALTER TABLE logs RENAME prochain_essai TO next_attempt_at;
ALTER TABLE logs RENAME bail TO lease;
ALTER TABLE logs RENAME bail_fin TO lease_expires_at;
ALTER TABLE logs RENAME erreur TO error;
ALTER TABLE logs RENAME version_ei TO ei_version;
ALTER TABLE logs RENAME combat_id TO fight_id;
ALTER TABLE logs RENAME portees TO represented_guilds;
ALTER TABLE compte_guildes RENAME TO account_guilds;
ALTER TABLE account_guilds RENAME compte_id TO account_id;
ALTER TABLE account_guilds RENAME guilde_id TO guild_id;
ALTER TABLE liens RENAME TO email_links;
ALTER TABLE email_links RENAME compte_id TO account_id;
ALTER TABLE email_links RENAME empreinte TO secret_hash;
ALTER TABLE email_links RENAME but TO purpose;
ALTER TABLE email_links RENAME courriel TO email;
ALTER TABLE email_links RENAME expire_le TO expires_at;
ALTER TABLE envois RENAME TO uploads;
ALTER TABLE uploads RENAME compte_id TO account_id;
ALTER TABLE uploads RENAME nom TO account_name;
ALTER TABLE uploads RENAME guildes TO guild_ids;
ALTER TABLE uploads RENAME guilde_id TO guild_id;
ALTER TABLE accounts RENAME CONSTRAINT comptes_pkey TO accounts_pkey;
ALTER TABLE tokens RENAME CONSTRAINT jetons_pkey TO tokens_pkey;
ALTER TABLE challenges RENAME CONSTRAINT defis_pkey TO challenges_pkey;
ALTER TABLE pairing_codes RENAME CONSTRAINT codes_pkey TO pairing_codes_pkey;
ALTER TABLE fights RENAME CONSTRAINT combats_pkey TO fights_pkey;
ALTER TABLE players RENAME CONSTRAINT joueurs_pkey TO players_pkey;
ALTER TABLE account_guilds RENAME CONSTRAINT compte_guildes_pkey TO account_guilds_pkey;
ALTER TABLE email_links RENAME CONSTRAINT liens_pkey TO email_links_pkey;
ALTER TABLE uploads RENAME CONSTRAINT envois_pkey TO uploads_pkey;
ALTER TABLE accounts RENAME CONSTRAINT comptes_gw2_id_key TO accounts_gw2_id_key;
ALTER TABLE accounts RENAME CONSTRAINT comptes_nom_key TO accounts_name_key;
ALTER TABLE accounts RENAME CONSTRAINT comptes_courriel_key TO accounts_email_key;
ALTER TABLE tokens RENAME CONSTRAINT jetons_empreinte_key TO tokens_secret_hash_key;
ALTER TABLE email_links RENAME CONSTRAINT liens_empreinte_key TO email_links_secret_hash_key;
ALTER TABLE tokens RENAME CONSTRAINT jetons_compte_id_fkey TO tokens_account_id_fkey;
ALTER TABLE pairing_codes RENAME CONSTRAINT codes_jeton_id_fkey TO pairing_codes_token_id_fkey;
ALTER TABLE players RENAME CONSTRAINT joueurs_combat_id_fkey TO players_fight_id_fkey;
ALTER TABLE logs RENAME CONSTRAINT logs_jeton_id_fkey TO logs_token_id_fkey;
ALTER TABLE logs RENAME CONSTRAINT logs_combat_id_fkey TO logs_fight_id_fkey;
ALTER TABLE account_guilds RENAME CONSTRAINT compte_guildes_compte_id_fkey TO account_guilds_account_id_fkey;
ALTER TABLE email_links RENAME CONSTRAINT liens_compte_id_fkey TO email_links_account_id_fkey;
ALTER TABLE uploads RENAME CONSTRAINT envois_log_id_fkey TO uploads_log_id_fkey;
ALTER TABLE uploads RENAME CONSTRAINT envois_compte_id_fkey TO uploads_account_id_fkey;
ALTER TABLE accounts RENAME CONSTRAINT comptes_check TO accounts_email_password_check;
ALTER TABLE accounts RENAME CONSTRAINT comptes_check1 TO accounts_vault_check;
ALTER TABLE accounts RENAME CONSTRAINT comptes_check2 TO accounts_initial_password_check;
ALTER TABLE tokens RENAME CONSTRAINT jetons_check TO tokens_account_check;
ALTER TABLE fights RENAME CONSTRAINT combats_resultat_check TO fights_result_check;
ALTER TABLE tokens RENAME CONSTRAINT jetons_genre_check TO tokens_kind_check;
ALTER TABLE email_links RENAME CONSTRAINT liens_but_check TO email_links_purpose_check;
ALTER TABLE logs RENAME CONSTRAINT logs_etat_check TO logs_status_check;
ALTER INDEX jetons_compte RENAME TO tokens_account;
ALTER INDEX combats_debut RENAME TO fights_started_at;
ALTER INDEX combats_boss RENAME TO fights_boss;
ALTER INDEX joueurs_combat RENAME TO players_fight;
ALTER INDEX logs_combat RENAME TO logs_fight;
ALTER INDEX envois_sans_guilde RENAME TO uploads_unassigned;
ALTER INDEX logs_file RENAME TO logs_queue;
ALTER SEQUENCE comptes_id_seq RENAME TO accounts_id_seq;
ALTER SEQUENCE jetons_id_seq RENAME TO tokens_id_seq;
ALTER SEQUENCE combats_id_seq RENAME TO fights_id_seq;
ALTER SEQUENCE joueurs_id_seq RENAME TO players_id_seq;
-- 'migrations' is created before any migration: in a new database, its column already has the new name.
-- PostgreSQL 18 also names the NOT NULL constraints, after their table and their column.
-- An index keeps its own copy of the names of its columns, which does not follow the table.
DO $$
DECLARE r record;
BEGIN
	IF EXISTS (SELECT FROM pg_attribute WHERE attrelid = 'migrations'::regclass AND attname = 'faite_le') THEN
		ALTER TABLE migrations RENAME faite_le TO applied_at;
	END IF;
	FOR r IN SELECT t.oid::regclass AS relation, c.conname AS old_name, t.relname || '_' || a.attname || '_not_null' AS new_name
		FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = c.conkey[1]
		WHERE c.contype = 'n' AND t.relnamespace = (SELECT relnamespace FROM pg_class WHERE oid = 'migrations'::regclass)
	LOOP
		IF r.old_name <> r.new_name THEN
			EXECUTE format('ALTER TABLE %s RENAME CONSTRAINT %I TO %I', r.relation, r.old_name, r.new_name);
		END IF;
	END LOOP;
	FOR r IN SELECT i.indexrelid::regclass AS relation, k.attname AS old_name, a.attname AS new_name
		FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid
		JOIN pg_attribute k ON k.attrelid = i.indexrelid
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[k.attnum - 1] AND a.attname <> k.attname
		WHERE t.relnamespace = (SELECT relnamespace FROM pg_class WHERE oid = 'migrations'::regclass)
	LOOP
		EXECUTE format('ALTER TABLE %s RENAME COLUMN %I TO %I', r.relation, r.old_name, r.new_name);
	END LOOP;
END $$;
`, `
-- Blocked accounts, apart from 'accounts' to survive a deletion. No name: account_hash is
-- an HMAC of gw2_id, with a secret kept out of the base; secret_check tells which secret.
CREATE TABLE account_blocks (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	account_hash text NOT NULL UNIQUE,
	secret_check text NOT NULL,
	blocked_at timestamptz NOT NULL DEFAULT now()
);
-- Last turn of each account in the conversion queue. No foreign key on purpose: checking it
-- would wait for an upload that locks the account, and could wait for the log in return.
CREATE TABLE conversion_turns (
	account_id bigint PRIMARY KEY, -- 0: log sent by an old token without any account
	turn bigint NOT NULL
);
CREATE SEQUENCE conversion_turn_seq;
-- Counts the recent uploads of an account.
CREATE INDEX logs_token ON logs (token_id, received_at);
`, `
-- Language of the mails sent to the account; existing accounts are French.
ALTER TABLE accounts ADD language text NOT NULL DEFAULT 'fr' CHECK (language IN ('fr', 'en'));
`}

type Database struct {
	*pgxpool.Pool
	folder string
}

// openDatabase waits for the database up to one minute: it may start after us.
func openDatabase(ctx context.Context, url, folder string) (*Database, error) {
	for _, d := range []string{"logs", "json", "tmp"} {
		if err := os.MkdirAll(filepath.Join(folder, d), 0o700); err != nil {
			return nil, err
		}
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The original error repeats the address: it is not printed.
		return nil, errors.New("adresse de la base PostgreSQL illisible")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.New("connexion à PostgreSQL impossible")
	}
	b := &Database{pool, folder}
	rateLimited := time.Now().Add(time.Minute)
	for {
		if err = b.Ping(ctx); err == nil {
			break
		}
		if ctx.Err() != nil || time.Now().After(rateLimited) {
			pool.Close()
			return nil, fmt.Errorf("PostgreSQL ne répond pas : %w", err)
		}
		slog.Warn("PostgreSQL not answering yet")
		time.Sleep(time.Second)
	}
	if err := pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error { return migrate(ctx, tx) }); err != nil {
		pool.Close()
		return nil, err
	}
	return b, nil
}

func migrate(ctx context.Context, tx pgx.Tx) error {
	// Only one instance of the server migrates at a time.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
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

func formatDateOrNil(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

// newSecret returns a random 256-bit value. The database only keeps its
// hash: there is nothing to guess, a simple hash is enough.
func newSecret(prefix string) string {
	random := make([]byte, 32)
	rand.Read(random)
	return prefix + base64.RawURLEncoding.EncodeToString(random)
}

func hashSecret(newSecret string) string {
	h := sha256.Sum256([]byte(newSecret))
	return hex.EncodeToString(h[:])
}

// Files. Their name comes from the hash of the content, never from the client. The
// database keeps their relative path, which allows moving the directory.

func logPath(sha, extension string) string { return filepath.Join("logs", sha[:2], sha+extension) }

func jsonPath(sha string) string { return filepath.Join("json", sha[:2], sha+".json.gz") }

func (b *Database) absolutePath(path string) string { return filepath.Join(b.folder, path) }

// moveIntoPlace moves a finished file to its final place.
func (b *Database) moveIntoPlace(source, path string) error {
	destination := b.absolutePath(path)
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	return os.Rename(source, destination)
}
