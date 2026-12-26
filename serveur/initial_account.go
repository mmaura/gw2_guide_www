package main

import (
	"context"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Initial account of a local server, prepared by local.sh from the settings of
// its owner. Its random password is written to the log at each start until the
// owner changes it: this is the only secret ever logged. The base keeps its
// hash only, so a password that is still initial is drawn again.

// InitialAccount comes from INITIAL_ACCOUNT_FILE: the mail address on the first
// line, a temporary sub-key on the second one, empty if it could not be made.
type InitialAccount struct{ Email, Subtoken string }

func parseInitialAccount(content string) *InitialAccount {
	email, subtoken, _ := strings.Cut(content, "\n")
	return &InitialAccount{strings.TrimSpace(email), strings.TrimSpace(subtoken)}
}

// The sub-key gives access to these addresses only. Without a challenge in
// them, it cannot be used on the routes of the site.
var initialAccountURLs = []string{"/v2/tokeninfo", "/v2/account"}

// local.sh asks for a shorter life. Issue date and expiry are both checked.
const initialSubtokenLife = 10 * time.Minute

// ensureInitialAccount never stops the server: a failure is only logged, by its
// technical cause and never with the address.
func (a *API) ensureInitialAccount(ctx context.Context) {
	if a.config.InitialAccount == nil {
		return
	}
	password, err := a.prepareInitialAccount(ctx, *a.config.InitialAccount)
	var refused refus
	switch {
	case errors.As(err, &refused):
		slog.Warn("initial account not ready", "code", refused.nom)
	case err != nil:
		slog.Warn("initial account not ready", "cause", err)
	case password == "":
		slog.Info("initial account left unchanged, its password was already chosen")
	default:
		slog.Info("initial account ready, this password works until it is changed or the server restarts", "password", password)
	}
}

// prepareInitialAccount returns the new password, or nothing if the account
// already has one chosen by its owner.
func (a *API) prepareInitialAccount(ctx context.Context, wanted InitialAccount) (password string, err error) {
	// The log of a deployed server may be kept or read elsewhere.
	if !onlyLocalOrigins(a.config.Origines) {
		return "", errors.New("ALLOWED_ORIGINS is not limited to this computer")
	}
	email, ok := normaliser(wanted.Email)
	if !ok {
		return "", errors.New("invalid mail address")
	}
	var id int64
	var initial bool
	proven := false
	err = a.base.QueryRow(ctx, "SELECT id, initial_password FROM accounts WHERE email = $1", email).Scan(&id, &initial)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if id, err = a.proveInitialAccount(ctx, wanted.Subtoken); err != nil {
			return "", err
		}
		proven = true
	case err != nil:
		return "", err
	case !initial:
		return "", nil
	}

	password = strings.ToLower(rand.Text()) // 26 letters and digits, 128 bits at least
	proof, err := passwordProof(email, password)
	if err != nil {
		return "", err
	}
	hash, err := a.preuves.empreindre(ctx, proof)
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, a.base, func(tx pgx.Tx) error {
		c, err := verrouiller(ctx, tx, id)
		if err != nil {
			return err
		}
		// Read again under the lock: the owner may have acted in the meantime.
		if err := tx.QueryRow(ctx, "SELECT initial_password FROM accounts WHERE id = $1", id).Scan(&initial); err != nil {
			return err
		}
		if c.Preuve != nil && !initial {
			password = ""
			return nil
		}
		if c.Preuve == nil && !proven {
			return errNonVerifie
		}
		// Same lock as confirmer, for the same reason.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, hashtext($2))", verrouCourriels, email); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE email = $1 AND id <> $2)", email, id).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return errCourrielPris
		}
		// As for a reset: the previous password opened the vault and the sessions.
		if _, err := tx.Exec(ctx, "UPDATE accounts SET email = $2, password_hash = $3, vault = NULL, initial_password = true WHERE id = $1", id, email, hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", id); err != nil {
			return err
		}
		return fermerSessions(ctx, tx, id, 0)
	})
	if err != nil {
		return "", err
	}
	return password, nil
}

// proveInitialAccount applies the rules of any creation: proven GW2 account and
// allowed guild. An account already verified is returned as it is.
func (a *API) proveInitialAccount(ctx context.Context, subtoken string) (int64, error) {
	if len(a.config.Guildes) == 0 {
		return 0, errors.New("no allowed guild, GUILDS is empty")
	}
	if subtoken == "" {
		return 0, errors.New("no sub-key, the Guild Wars 2 API did not give one at launch")
	}
	if len(subtoken) > 4096 || !formatSousCle.MatchString(subtoken) {
		return 0, errors.New("unreadable sub-key")
	}
	now := time.Now()
	g, err := a.gw2.verifier(ctx, subtoken, initialAccountURLs, now.Add(-initialSubtokenLife), now.Add(initialSubtokenLife))
	switch {
	case errors.Is(err, errSousCle):
		return 0, errors.New("sub-key refused or expired, launch the server again")
	case errors.Is(err, errGW2):
		return 0, errors.New("Guild Wars 2 API unavailable, launch the server again later")
	case err != nil:
		return 0, err
	}
	id, err := a.registerUnverified(ctx, g)
	if errors.Is(err, errDejaVerifie) {
		err = nil
	}
	return id, err
}

func onlyLocalOrigins(origins []string) bool {
	for _, o := range origins {
		u, err := url.Parse(o)
		if err != nil || u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
			return false
		}
	}
	return len(origins) > 0
}

// passwordProof is the computation of « deriver » in src/lib/chiffrement.js, for
// a normalized address and an ASCII password. testdata/password-proof.json,
// checked by the tests of both sides, keeps them identical.
func passwordProof(email, password string) ([]byte, error) {
	const version, rounds = "gw2-portail-v1", 600_000
	salt := sha256.Sum256([]byte(version + "|" + email))
	base, err := pbkdf2.Key(sha256.New, password, salt[:], rounds, 32)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, base, nil, version+"|preuve", 32)
}
