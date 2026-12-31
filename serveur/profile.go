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

// Verified account: mail address, password, encrypted API key.
// Contract: memoire/compte-utilisateur.md.

const (
	signupPurpose         = "signup"
	passwordResetPurpose  = "password_reset"
	signupDuration        = 24 * time.Hour
	passwordResetDuration = time.Hour
)

var (
	errInvalidCredentials = refusal{http.StatusForbidden, "invalid_credentials", "wrong email address or password"}
	errInvalidLink        = refusal{http.StatusForbidden, "invalid_link", "unknown, expired or already used link"}
	errAlreadyVerified    = refusal{http.StatusConflict, "already_verified", "this account is already verified"}
	errDifferentAccount   = refusal{http.StatusConflict, "different_account", "this key belongs to another Guild Wars 2 account"}
	errEmailTaken         = refusal{http.StatusConflict, "email_taken", "this email address is already used by another account"}
	errVaultEmpty         = refusal{http.StatusNotFound, "vault_empty", "no key is stored on the server"}
	errEmailDisabled      = refusal{http.StatusServiceUnavailable, "email_disabled", "this server does not send emails"}
)

var (
	// Stricter than the standard: no quotes, no space, no line break.
	emailFormat = regexp.MustCompile("^[a-z0-9.!#$%&'*+/=?^_`{|}~-]{1,64}@([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
	// 12 bytes of IV, then at least the 16-byte tag.
	vaultFormat = regexp.MustCompile(`^v1\.[A-Za-z0-9_-]{16}\.[A-Za-z0-9_-]{22,400}$`)
)

func normalizeEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	return email, len(email) <= 254 && emailFormat.MatchString(email)
}

func (a *API) readEmail(w http.ResponseWriter, text string) (string, bool) {
	email, ok := normalizeEmail(text)
	if !ok {
		writeErrorCode(w, http.StatusBadRequest, "invalid_email", "invalid email address")
	}
	return email, ok
}

func requireProof(w http.ResponseWriter, text string) ([]byte, bool) {
	p, ok := decodeProof(text)
	if !ok {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "unreadable password proof")
	}
	return p, ok
}

// accountRow is a row of the accounts table, locked.
type accountRow struct {
	ID                               int64
	GW2ID                            string
	Name, Email, PasswordHash, Vault *string
}

// lockAccount comes before any write to an account: two requests on the
// same account follow each other, and take their locks in the same order.
func lockAccount(ctx context.Context, tx pgx.Tx, id int64) (c accountRow, err error) {
	err = tx.QueryRow(ctx, "SELECT id, gw2_id, name, email, password_hash, vault FROM accounts WHERE id = $1 FOR UPDATE", id).
		Scan(&c.ID, &c.GW2ID, &c.Name, &c.Email, &c.PasswordHash, &c.Vault)
	return
}

// withAccount locks the account of a session, then reads the session again: closed
// meanwhile by another request, it changes nothing anymore.
func (a *API) withAccount(ctx context.Context, j Token, action func(pgx.Tx, accountRow) error) error {
	return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		c, err := lockAccount(ctx, tx, *j.Account)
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
		return action(tx, c)
	})
}

type sessionResponse struct {
	Token       string   `json:"token"`
	ID          int64    `json:"id"`
	AccountName *string  `json:"account_name"`
	AccountID   string   `json:"account_id"`
	Verified    bool     `json:"verified"`
	Scopes      []string `json:"scopes"`
	ExpiresAt   *string  `json:"expires_at"`
}

func (a *API) openSession(ctx context.Context, tx pgx.Tx, c accountRow) (sessionResponse, error) {
	j, plain, err := createToken(ctx, tx, "password", &c.ID, "Site, avec le mot de passe", a.config.SiteDuration)
	return sessionResponse{plain, j.ID, c.Name, strconv.FormatInt(c.ID, 10), c.PasswordHash != nil, j.Scopes, formatDateOrNil(j.ExpiresAt)}, err
}

// closeSessions closes the site sessions, except one. Devices remain.
func closeSessions(ctx context.Context, tx pgx.Tx, accountID, except int64) error {
	_, err := tx.Exec(ctx, "UPDATE tokens SET revoked_at = now() WHERE account_id = $1 AND id <> $2 AND kind = 'password' AND revoked_at IS NULL", accountID, except)
	return err
}

// detachAccount turns an account back into an unverified one, with no access at all.
func detachAccount(ctx context.Context, tx pgx.Tx, id int64) error {
	for _, query := range []string{
		"UPDATE accounts SET email = NULL, password_hash = NULL, vault = NULL, initial_password = false WHERE id = $1",
		"DELETE FROM email_links WHERE account_id = $1",
		"DELETE FROM account_guilds WHERE account_id = $1",
		"UPDATE tokens SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL",
	} {
		if _, err := tx.Exec(ctx, query, id); err != nil {
			return err
		}
	}
	return nil
}

func (b *Database) detachByName(ctx context.Context, name string) error {
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE name = $1 FOR UPDATE", name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("aucun compte de ce nom (attendu : Nom.1234)")
		} else if err != nil {
			return err
		}
		return detachAccount(ctx, tx, id)
	})
}

func (a *API) profile(w http.ResponseWriter, r *http.Request) {
	j := tokenFrom(r)
	p := struct {
		AccountID   string  `json:"account_id"`
		AccountName *string `json:"account_name"`
		Verified    bool    `json:"verified"`
		Email       *string `json:"email"`
		Vault       bool    `json:"vault"`
		LoginMethod string  `json:"login_method"`
		GuildCount  int     `json:"guild_count"`
		ExpiresAt   string  `json:"membership_expires_at"`
		Language    string  `json:"language"`
	}{AccountID: strconv.FormatInt(*j.Account, 10), LoginMethod: j.Kind}
	err := a.db.QueryRow(r.Context(), "SELECT name, password_hash IS NOT NULL, email, vault IS NOT NULL, language FROM accounts WHERE id = $1", *j.Account).
		Scan(&p.AccountName, &p.Verified, &p.Email, &p.Vault, &p.Language)
	guilds, provenAt, guildsErr := a.guildsOf(r.Context(), a.db, *j.Account)
	if err := errors.Join(err, guildsErr); err != nil {
		a.internalError(w, r, err)
		return
	}
	p.GuildCount, p.ExpiresAt = len(guilds), date(provenAt.Add(membershipDuration))
	writeJSON(w, http.StatusOK, p)
}

// membership proves again the guilds of the signed-in account.
func (a *API) membership(w http.ResponseWriter, r *http.Request) {
	var q accountProof
	if !readJSON(w, r, &q) {
		return
	}
	g, ok := a.proveAccount(w, r, q)
	if !ok {
		return
	}
	ctx := r.Context()
	err := a.withAccount(ctx, tokenFrom(r), func(tx pgx.Tx, c accountRow) error {
		if c.GW2ID != g.ID {
			return errDifferentAccount
		}
		if _, err := saveAccount(ctx, tx, g); err != nil {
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

// requestAccount proves a GW2 account, without a session, then sends the link that
// verifies an address. The response leaves before any lookup of the address: neither
// its content nor its duration tells whether it is known. Only its mailbox
// learns it.
func (a *API) requestAccount(w http.ResponseWriter, r *http.Request) {
	var q struct {
		accountProof
		Email    string `json:"email"`
		Language string `json:"language"` // of the page; absent: French
	}
	if !readJSON(w, r, &q) {
		return
	}
	// Checked before the proof, which can be used only once.
	email, ok := a.readEmail(w, q.Email)
	if !ok {
		return
	}
	language := q.Language
	if language == "" {
		language = defaultLanguage
	}
	if !requireLanguage(w, language) {
		return
	}
	if !a.mailer.enabled() {
		a.fail(w, r, errEmailDisabled)
		return
	}
	g, ok := a.proveAccount(w, r, q.accountProof)
	if !ok {
		return
	}
	id, err := a.registerUnverified(r.Context(), g, language)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.sendInBackground(w, r, strconv.FormatInt(id, 10), email, func(ctx context.Context) (m mailMessage, err error) {
		link := newSecret("")
		err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			c, err := lockAccount(ctx, tx, id)
			if err != nil {
				return err
			}
			if c.PasswordHash != nil {
				return errAlreadyVerified
			}
			// In both cases: otherwise an old link that is still valid would tell
			// that the new address is known.
			if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", c.ID); err != nil {
				return err
			}
			// The language of the account which has the address, not of the request.
			var owner string
			switch err := tx.QueryRow(ctx, "SELECT language FROM accounts WHERE email = $1", email).Scan(&owner); {
			case err == nil:
				m = emailTakenMessage(owner, a.accountPageURL(owner))
				return nil
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
			m = signupMessage(language, a.emailLinkURL(language, link), c.Name)
			return createEmailLink(ctx, tx, c.ID, signupPurpose, email, link, signupDuration)
		})
		return
	})
}

// registerUnverified stores a proven GW2 account and its guilds, if any. A blocked
// account is refused, even deleted since. A verified account is refused and left untouched: only its own session may change it.
func (a *API) registerUnverified(ctx context.Context, g gw2Account, language string) (id int64, err error) {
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
			return errAlreadyVerified
		}
		if id, err = saveAccount(ctx, tx, g); err != nil {
			return err
		}
		// Empty: the request comes from no page, the language of the account is kept.
		if _, err := tx.Exec(ctx, "UPDATE accounts SET language = COALESCE(NULLIF($2, ''), language) WHERE id = $1", id, language); err != nil {
			return err
		}
		return a.saveGuilds(ctx, tx, id, recordedGuilds(*g.Guilds))
	})
	return id, err
}

// requestPasswordReset sends the reset link, with the same precautions.
func (a *API) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	email, ok := a.readEmail(w, q.Email)
	if !ok {
		return
	}
	a.sendInBackground(w, r, "", email, func(ctx context.Context) (m mailMessage, err error) {
		link := newSecret("")
		err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			var id int64
			var gw2ID, language string
			var name *string
			err := tx.QueryRow(ctx, "SELECT id, gw2_id, name, language FROM accounts WHERE email = $1 FOR UPDATE", email).Scan(&id, &gw2ID, &name, &language)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // unknown address: no mail
			} else if err != nil {
				return err
			}
			if err := a.refuseBlocked(ctx, tx, gw2ID); err != nil {
				return err // no mail either
			}
			m = passwordResetMessage(language, a.emailLinkURL(language, link), name)
			return createEmailLink(ctx, tx, id, passwordResetPurpose, email, link, passwordResetDuration)
		})
		return
	})
}

// accountPages gives, per language, the address of the account page and the name of
// the anchor which carries a link (src/routes.js).
var accountPages = map[string]struct{ path, anchor string }{
	defaultLanguage: {"/compte/", "lien"},
	"en":            {"/en/account/", "link"},
}

func (a *API) accountPageURL(language string) string {
	return a.config.SMTP.Site + accountPages[language].path
}

func (a *API) emailLinkURL(language, token string) string {
	return a.accountPageURL(language) + "#" + accountPages[language].anchor + "=" + token
}

// requireLanguage refuses to record an unknown language.
func requireLanguage(w http.ResponseWriter, language string) bool {
	ok := knownLanguage(language)
	if !ok {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "unknown language")
	}
	return ok
}

// setLanguage changes the language of the mails sent to the signed-in account.
func (a *API) setLanguage(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Language string `json:"language"`
	}
	if !readJSON(w, r, &q) || !requireLanguage(w, q.Language) {
		return
	}
	err := a.withAccount(r.Context(), tokenFrom(r), func(tx pgx.Tx, c accountRow) error {
		_, err := tx.Exec(r.Context(), "UPDATE accounts SET language = $2 WHERE id = $1", c.ID, q.Language)
		return err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"language": q.Language})
}

// createEmailLink cancels the previous link of the same account.
func createEmailLink(ctx context.Context, tx pgx.Tx, accountID int64, purpose, email, link string, duration time.Duration) error {
	_, err := tx.Exec(ctx, `INSERT INTO email_links (account_id, secret_hash, purpose, email, expires_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (account_id) DO UPDATE SET secret_hash = excluded.secret_hash, purpose = excluded.purpose,
			email = excluded.email, expires_at = excluded.expires_at`,
		accountID, hashSecret(link), purpose, email, time.Now().Add(duration))
	return err
}

// sendInBackground answers 202, then prepares and sends the mail in the background.
func (a *API) sendInBackground(w http.ResponseWriter, r *http.Request, accountKey, email string, prepare func(context.Context) (mailMessage, error)) {
	if !a.mailer.enabled() {
		a.fail(w, r, errEmailDisabled)
		return
	}
	if accountKey != "" && !a.allowRate(w, &a.accountEmailLimit, accountKey) || !a.allowRate(w, &a.emailLimit, email) {
		return
	}
	queued := a.mailer.enqueue(func(ctx context.Context) {
		m, err := prepare(ctx)
		if err == nil && m.subject != "" {
			err = a.mailer.send(ctx, email, m)
		}
		if err != nil && !errors.As(err, new(refusal)) {
			slog.Error("email not sent", "error", err) // never the address
		}
	})
	if !queued {
		w.Header().Set("Retry-After", "30")
		writeErrorCode(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"requested": true})
}

// previewEmailLink tells what a link will do, without consuming it.
func (a *API) previewEmailLink(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	var email, purpose string
	var name *string
	err := a.db.QueryRow(r.Context(), `SELECT l.email, c.name, l.purpose FROM email_links l JOIN accounts c ON c.id = l.account_id
		WHERE l.secret_hash = $1 AND l.expires_at > now()`, hashSecret(q.Token)).Scan(&email, &name, &purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errInvalidLink
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": email, "account_name": name, "purpose": purpose})
}

// confirmEmailLink consumes a link and records the password.
func (a *API) confirmEmailLink(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Token string `json:"token"`
		Proof string `json:"password_proof"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	proof, ok := requireProof(w, q.Proof)
	if !ok {
		return
	}
	ctx := r.Context()
	// Read first: a made-up link costs no computation, and the account can be
	// locked before the link, as everywhere else.
	var id int64
	err := a.db.QueryRow(ctx, "SELECT account_id FROM email_links WHERE secret_hash = $1 AND expires_at > now()", hashSecret(q.Token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errInvalidLink
	}
	var newHash string
	if err == nil {
		newHash, err = a.proofs.hashProof(ctx, proof)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var s sessionResponse
	taken := false
	err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		c, err := lockAccount(ctx, tx, id)
		if err != nil {
			return err
		}
		var purpose, email string
		err = tx.QueryRow(ctx, "DELETE FROM email_links WHERE secret_hash = $1 AND expires_at > now() RETURNING purpose, email", hashSecret(q.Token)).Scan(&purpose, &email)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidLink
		} else if err != nil {
			return err
		}
		if err := a.refuseBlocked(ctx, tx, c.GW2ID); err != nil {
			return err
		}
		switch {
		case purpose == signupPurpose && c.PasswordHash == nil:
			// A lock per address rather than a uniqueness error: PostgreSQL
			// would write the address to its own log.
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, hashtext($2))", emailsLock, email); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE email = $1)", email).Scan(&taken); err != nil || taken {
				return err // taken: the link is consumed anyway
			}
			_, err = tx.Exec(ctx, "UPDATE accounts SET email = $2, password_hash = $3 WHERE id = $1", id, email, newHash)
		case purpose == passwordResetPurpose && c.Email != nil && *c.Email == email:
			// The old encryption key is lost: the vault is of no use anymore.
			if _, err = tx.Exec(ctx, "UPDATE accounts SET password_hash = $2, vault = NULL, initial_password = false WHERE id = $1", id, newHash); err == nil {
				err = closeSessions(ctx, tx, id, 0)
			}
		default:
			return errInvalidLink
		}
		if err != nil {
			return err
		}
		c.PasswordHash = &newHash
		s, err = a.openSession(ctx, tx, c)
		return err
	})
	if err == nil && taken {
		err = errEmailTaken
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

// signIn opens a session with the address and the password proof.
func (a *API) signIn(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Email string `json:"email"`
		Proof string `json:"password_proof"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	email, ok := a.readEmail(w, q.Email)
	if !ok {
		return
	}
	proof, ok := requireProof(w, q.Proof)
	if !ok || !a.allowRate(w, &a.signinLimit, email) {
		return
	}
	ctx := r.Context()
	var id int64
	var known string
	err := a.db.QueryRow(ctx, "SELECT id, password_hash FROM accounts WHERE email = $1", email).Scan(&id, &known)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.internalError(w, r, err)
		return
	}
	match, err := a.proofs.check(ctx, proof, known)
	if err == nil && !match {
		err = errInvalidCredentials
	}
	var s sessionResponse
	if err == nil {
		err = pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			c, err := lockAccount(ctx, tx, id)
			if err != nil {
				return err
			}
			if c.PasswordHash == nil || *c.PasswordHash != known { // changed during the computation
				return errInvalidCredentials
			}
			// Only told to who knows the password.
			if err := a.refuseBlocked(ctx, tx, c.GW2ID); err != nil {
				return err
			}
			s, err = a.openSession(ctx, tx, c)
			return err
		})
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

// afterPasswordProof asks for the password again before a serious action.
func (a *API) afterPasswordProof(w http.ResponseWriter, r *http.Request, text string, action func(pgx.Tx, accountRow) error) bool {
	j := tokenFrom(r)
	proof, ok := requireProof(w, text)
	if !ok || !a.allowRate(w, &a.signinLimit, "compte "+strconv.FormatInt(*j.Account, 10)) {
		return false
	}
	ctx := r.Context()
	var known *string
	err := a.db.QueryRow(ctx, "SELECT password_hash FROM accounts WHERE id = $1", *j.Account).Scan(&known)
	if err == nil && known == nil {
		err = errInvalidToken // account deleted meanwhile
	}
	if err == nil {
		var match bool
		if match, err = a.proofs.check(ctx, proof, *known); err == nil && !match {
			err = errInvalidCredentials
		}
	}
	if err == nil {
		err = a.withAccount(ctx, j, func(tx pgx.Tx, c accountRow) error {
			if c.PasswordHash == nil || *c.PasswordHash != *known {
				return errInvalidCredentials
			}
			return action(tx, c)
		})
	}
	if err != nil {
		a.fail(w, r, err)
	}
	return err == nil
}

func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Proof    string          `json:"password_proof"`
		NewProof string          `json:"new_password_proof"`
		Vault    json.RawMessage `json:"vault"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	newHash, ok := requireProof(w, q.NewProof)
	if !ok {
		return
	}
	// The field is required, even if null: an omission would erase the player's key.
	var vault *string
	if json.Unmarshal(q.Vault, &vault) != nil || vault != nil && !vaultFormat.MatchString(*vault) || len(bytes.TrimSpace(q.Vault)) == 0 {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "vault expected, or null to erase it")
		return
	}
	ctx := r.Context()
	if a.afterPasswordProof(w, r, q.Proof, func(tx pgx.Tx, c accountRow) error {
		hash, err := a.proofs.hashProof(ctx, newHash)
		if err != nil {
			return err
		}
		// Sending the initial password again does not make it a chosen one.
		if _, err := tx.Exec(ctx, "UPDATE accounts SET password_hash = $2, vault = $3, initial_password = initial_password AND $4 WHERE id = $1",
			c.ID, hash, vault, q.NewProof == q.Proof); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", c.ID); err != nil {
			return err
		}
		return closeSessions(ctx, tx, c.ID, tokenFrom(r).ID)
	}) {
		writeJSON(w, http.StatusOK, map[string]bool{"changed": true})
	}
}

func (a *API) deleteAccount(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Proof string `json:"password_proof"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	if a.afterPasswordProof(w, r, q.Proof, func(tx pgx.Tx, c accountRow) error { return detachAccount(r.Context(), tx, c.ID) }) {
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	}
}

func (a *API) readVault(w http.ResponseWriter, r *http.Request) {
	var vault *string
	err := a.db.QueryRow(r.Context(), "SELECT vault FROM accounts WHERE id = $1", *tokenFrom(r).Account).Scan(&vault)
	if err == nil && vault == nil {
		err = errVaultEmpty
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"vault": *vault})
}

func (a *API) writeVault(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Vault string `json:"vault"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	if !vaultFormat.MatchString(q.Vault) {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "unreadable vault")
		return
	}
	a.changeVault(w, r, &q.Vault)
}

func (a *API) eraseVault(w http.ResponseWriter, r *http.Request) { a.changeVault(w, r, nil) }

func (a *API) changeVault(w http.ResponseWriter, r *http.Request, vault *string) {
	err := a.withAccount(r.Context(), tokenFrom(r), func(tx pgx.Tx, c accountRow) error {
		_, err := tx.Exec(r.Context(), "UPDATE accounts SET vault = $2 WHERE id = $1", c.ID, vault)
		return err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stored": vault != nil})
}
