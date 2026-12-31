package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Scopes of a token: what it allows.
const (
	scopeUpload = "upload" // send logs and follow one's own
	scopeManage = "manage" // site session: manage one's account, pair a device
)

// Token kinds and their scopes. Old "api_key" rows remain, all revoked.
var kindScopes = map[string][]string{
	"password": {scopeUpload, scopeManage},
	"device":   {scopeUpload},
}

type Token struct {
	ID        int64
	Kind      string
	Account   *int64 // never nil for an active token
	Verified  bool   // verified account, read again at each request
	Scopes    []string
	ExpiresAt *time.Time
}

func (j Token) isSiteSession() bool { return j.Kind == "password" }

func (j Token) allows(scope string) bool { return slices.Contains(j.Scopes, scope) }

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// createToken returns the token in clear, only once.
func createToken(ctx context.Context, e queryRower, kind string, account *int64, name string, duration time.Duration) (j Token, clear string, err error) {
	if name == "" {
		return j, "", errors.New("missing token name")
	}
	clear = newSecret("gw2h_")
	end := time.Now().Add(duration)
	j = Token{Kind: kind, Account: account, Scopes: kindScopes[kind], ExpiresAt: &end}
	err = e.QueryRow(ctx, `INSERT INTO tokens (kind, account_id, name, scopes, secret_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		kind, account, name, j.Scopes, hashSecret(clear), j.ExpiresAt).Scan(&j.ID)
	return j, clear, err
}

const activeToken = "revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())"

func (b *Database) checkToken(ctx context.Context, clear string) (j Token, valid bool, err error) {
	err = b.QueryRow(ctx, `SELECT j.id, kind, account_id, scopes, expires_at, c.password_hash IS NOT NULL
		FROM tokens j LEFT JOIN accounts c ON c.id = account_id WHERE secret_hash = $1 AND `+activeToken,
		hashSecret(clear)).Scan(&j.ID, &j.Kind, &j.Account, &j.Scopes, &j.ExpiresAt, &j.Verified)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, false, nil
	}
	if err == nil { // to the nearest hour: one write per call would be useless
		_, err = b.Exec(ctx, "UPDATE tokens SET last_seen_at = now() WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < now() - interval '1 hour')", j.ID)
	}
	return j, err == nil, err
}

func (b *Database) revokeToken(ctx context.Context, id int64) error {
	r, err := b.Exec(ctx, "UPDATE tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL", id)
	if err == nil && r.RowsAffected() == 0 {
		err = newError("cli.error.noActiveToken", "id", strconv.FormatInt(id, 10))
	}
	return err
}
