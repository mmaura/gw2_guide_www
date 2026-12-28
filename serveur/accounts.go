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

// Proof of a player's GW2 account and pairing of their devices.
// Contracts: memoire/historique.md, memoire/programme-pc.md and memoire/compte-utilisateur.md.

const (
	challengeDuration   = 5 * time.Minute
	pairingCodeDuration = 2 * time.Minute
)

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		writeErrorCode(w, http.StatusBadRequest, "bad_request", "unreadable or incomplete JSON")
		return false
	}
	return true
}

// challenge gives the browser what it needs to make a subtoken valid here, once
// only and for a few minutes.
func (a *API) challenge(w http.ResponseWriter, r *http.Request) {
	challenge := newSecret("")
	// To the second: that is the precision of a subtoken's dates.
	expire := time.Now().Add(challengeDuration).Truncate(time.Second)
	_, err := a.db.Exec(r.Context(), "DELETE FROM challenges WHERE expires_at < now()")
	if err == nil {
		// Addresses that were never confirmed do not stay in the database.
		_, err = a.db.Exec(r.Context(), "DELETE FROM email_links WHERE expires_at < now()")
	}
	if err == nil {
		_, err = a.db.Exec(r.Context(), "INSERT INTO challenges (secret_hash, expires_at) VALUES ($1, $2)", hashSecret(challenge), expire)
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"challenge": challenge, "permissions": []string{"account"}, "urls": challengeURLs(challenge), "expires_at": date(expire)})
}

// accountProof is the part of a request that proves a GW2 account.
type accountProof struct {
	Challenge string `json:"challenge"`
	Subtoken  string `json:"subtoken"`
}

// proveAccount checks the subtoken received and returns the player's GW2 account.
// On refusal, the response is already written.
func (a *API) proveAccount(w http.ResponseWriter, r *http.Request, q accountProof) (c gw2Account, ok bool) {
	ctx := r.Context()
	reject := func() {
		writeErrorCode(w, http.StatusForbidden, "invalid_subtoken", "subtoken refused: it must answer the challenge, with the account permission only")
	}
	if len(q.Subtoken) > 4096 || !subtokenFormat.MatchString(q.Subtoken) {
		reject()
		return
	}
	// The challenge is consumed before any call: it serves only once, even if
	// two instances of the server receive it at the same time.
	var created, expire time.Time
	err := a.db.QueryRow(ctx, "DELETE FROM challenges WHERE secret_hash = $1 RETURNING created_at, expires_at", hashSecret(q.Challenge)).Scan(&created, &expire)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && time.Now().After(expire) {
		writeErrorCode(w, http.StatusForbidden, "invalid_challenge", "unknown, expired or already used challenge")
		return
	} else if err != nil {
		a.internalError(w, r, err)
		return
	}
	if !a.allowRate(w, &a.gw2Limit, "") {
		return
	}
	c, err = a.gw2.verify(ctx, q.Subtoken, challengeURLs(q.Challenge), created, expire)
	switch {
	case errors.Is(err, errSubtoken):
		reject()
	case errors.Is(err, errGW2):
		slog.Warn("GW2 API", "error", err)
		writeErrorCode(w, http.StatusBadGateway, "gw2_unavailable", "Guild Wars 2 API unavailable")
	case err != nil:
		a.internalError(w, r, err)
	}
	return c, err == nil
}

// saveAccount creates the account or updates its name.
func saveAccount(ctx context.Context, tx pgx.Tx, c gw2Account) (id int64, err error) {
	// A name freed by a name change may be taken again by someone else.
	if _, err = tx.Exec(ctx, "UPDATE accounts SET name = NULL WHERE name = $1 AND gw2_id <> $2", c.Name, c.ID); err != nil {
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO accounts (gw2_id, name, membership_verified_at) VALUES ($1, $2, now())
		ON CONFLICT (gw2_id) DO UPDATE SET name = excluded.name RETURNING id`, c.ID, c.Name).Scan(&id)
	return
}

type tokenView struct {
	ID        int64   `json:"id"`
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt *string `json:"expires_at"`
	SeenAt    *string `json:"last_seen_at"`
	Current   bool    `json:"current"`
}

func (a *API) listTokens(w http.ResponseWriter, r *http.Request) {
	j := tokenFrom(r)
	list, err := queryAll(r.Context(), a.db, func(l row) (v tokenView, err error) {
		var created time.Time
		var expire, seen *time.Time
		err = l.Scan(&v.ID, &v.Kind, &v.Name, &created, &expire, &seen)
		v.CreatedAt, v.ExpiresAt, v.SeenAt, v.Current = date(created), formatDateOrNil(expire), formatDateOrNil(seen), v.ID == j.ID
		return
	}, `SELECT id, CASE WHEN kind = 'device' THEN kind ELSE 'site' END, name, created_at, expires_at, last_seen_at
		FROM tokens WHERE account_id = $1 AND `+activeToken+" ORDER BY id", j.Account)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
}

func (a *API) revoke(w http.ResponseWriter, r *http.Request) {
	res, err := a.db.Exec(r.Context(), "UPDATE tokens SET revoked_at = now() WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL",
		pathID(r), tokenFrom(r).Account)
	if err != nil {
		a.internalError(w, r, err)
	} else if res.RowsAffected() == 0 {
		writeErrorCode(w, http.StatusNotFound, "device_not_found", "unknown or already revoked device")
	} else {
		writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
	}
}

func (a *API) createPairingCode(w http.ResponseWriter, r *http.Request) {
	// Without a verified account, the device could not upload anything.
	if err := mayUpload(tokenFrom(r)); err != nil {
		a.fail(w, r, err)
		return
	}
	// Said before the player starts the PC program; exchangePairingCode decides.
	if err := a.checkDevices(r.Context(), a.db, *tokenFrom(r).Account); err != nil {
		a.fail(w, r, err)
		return
	}
	code := newSecret("")
	expire := time.Now().Add(pairingCodeDuration)
	_, err := a.db.Exec(r.Context(), "DELETE FROM pairing_codes WHERE expires_at < now()")
	if err == nil {
		_, err = a.db.Exec(r.Context(), "INSERT INTO pairing_codes (secret_hash, token_id, expires_at) VALUES ($1, $2, $3)", hashSecret(code), tokenFrom(r).ID, expire)
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"code": code, "expires_at": date(expire)})
}

func refuseCode(w http.ResponseWriter) {
	writeErrorCode(w, http.StatusForbidden, "invalid_code", "unknown, expired or already used code")
}

// previewPairing tells which account a code leads to, without consuming it.
func (a *API) previewPairing(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	var name *string
	var expire time.Time
	err := a.db.QueryRow(r.Context(), `SELECT c.name, pairing_codes.expires_at FROM pairing_codes
		JOIN tokens j ON j.id = pairing_codes.token_id AND j.revoked_at IS NULL AND j.expires_at > now()
		JOIN accounts c ON c.id = j.account_id
		WHERE pairing_codes.secret_hash = $1 AND pairing_codes.expires_at > now()`, hashSecret(q.Code)).Scan(&name, &expire)
	if errors.Is(err, pgx.ErrNoRows) {
		refuseCode(w)
	} else if err != nil {
		a.internalError(w, r, err)
	} else {
		writeJSON(w, http.StatusOK, map[string]any{"account_name": name, "expires_at": date(expire)})
	}
}

func (a *API) exchangePairingCode(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code       string `json:"code"`
		DeviceName string `json:"device_name"`
	}
	if !readJSON(w, r, &q) {
		return
	}
	q.DeviceName = strings.TrimSpace(q.DeviceName)
	if n := utf8.RuneCountInString(q.DeviceName); n < 1 || n > 60 || strings.ContainsFunc(q.DeviceName, func(c rune) bool { return !unicode.IsPrint(c) }) {
		writeErrorCode(w, http.StatusBadRequest, "invalid_device_name", "device name expected, 60 characters at most")
		return
	}
	ctx := r.Context()
	var j Token
	var plain string
	var name *string
	err := pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		var accountID, session int64
		// DELETE … RETURNING: only one exchange can succeed.
		if err := tx.QueryRow(ctx, `WITH used AS (DELETE FROM pairing_codes WHERE secret_hash = $1 AND expires_at > now() RETURNING token_id)
			SELECT c.id, c.name, j.id FROM used
			JOIN tokens j ON j.id = used.token_id AND j.revoked_at IS NULL AND j.expires_at > now()
			JOIN accounts c ON c.id = j.account_id`, hashSecret(q.Code)).Scan(&accountID, &name, &session); err != nil {
			return err
		}
		// Simultaneous pairings of an account follow each other.
		if _, err := lockAccount(ctx, tx, accountID); err != nil {
			return err
		}
		// Read again under the lock: the account may just have been blocked or deleted.
		if err := tx.QueryRow(ctx, "SELECT id FROM tokens WHERE id = $1 AND "+activeToken, session).Scan(&session); err != nil {
			return err
		}
		// A refusal cancels the transaction: the code stays valid, the player
		// can revoke a device and use it again.
		if err := a.checkDevices(ctx, tx, accountID); err != nil {
			return err
		}
		var err error
		j, plain, err = createToken(ctx, tx, "device", &accountID, q.DeviceName, a.config.DeviceDuration)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		refuseCode(w)
		return
	} else if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": plain, "id": j.ID, "account_name": name, "scopes": j.Scopes, "expires_at": formatDateOrNil(j.ExpiresAt)})
}
