package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// Safeguards against abuse: quotas, devices, queue, disk space and blocked
// accounts. Rules: memoire/compte-utilisateur.md.
//
// Lock order, everywhere: account row, queueLock, log row.

var (
	errUploadQuota  = refusal{http.StatusTooManyRequests, "upload_quota_exceeded", "upload quota of this account reached, try again later"}
	errAccountQueue = refusal{http.StatusTooManyRequests, "account_queue_full", "too many logs of this account are waiting for their conversion, try again later"}
	errQueue        = refusal{http.StatusServiceUnavailable, "queue_full", "too many logs are waiting for their conversion, try again later"}
	errStorage      = refusal{http.StatusServiceUnavailable, "storage_full", "not enough disk space on the server, try again later"}
	errDeviceLimit  = refusal{http.StatusConflict, "device_limit_reached", "this account already has the maximum number of devices, revoke one first"}
	errBlocked      = refusal{http.StatusForbidden, "account_blocked", "this account is blocked on this server"}
)

// Retry-After of the refusals whose end cannot be computed.
const (
	queueRetry   = 5 * time.Minute
	storageRetry = 30 * time.Minute
)

// retryLater is a temporary refusal: echec adds Retry-After to its answer.
type retryLater struct {
	refusal refusal
	after   time.Duration
}

func (e retryLater) Error() string { return e.refusal.Error() }
func (e retryLater) Unwrap() error { return e.refusal }

func (e retryLater) seconds() string {
	return strconv.Itoa(max(1, int(math.Ceil(e.after.Seconds()))))
}

// freeSpace returns the bytes this program may still write in a directory.
func freeSpace(directory string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(directory, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

// checkStorage runs before the body of an upload is read.
func (a *API) checkStorage() error {
	free, err := a.freeSpace(a.db.folder)
	if err == nil && free < a.config.MinFreeSpace {
		return retryLater{errStorage, storageRetry}
	}
	return err
}

// lockSender locks the account of an upload, then checks it again: it may have
// been deleted or blocked while the body was being read.
func (a *API) lockSender(ctx context.Context, tx pgx.Tx, j Token) error {
	c, err := lockAccount(ctx, tx, *j.Account)
	if err != nil {
		return err
	}
	if err := a.refuseBlocked(ctx, tx, c.GW2ID); err != nil {
		return err
	}
	if c.PasswordHash == nil {
		return errNotVerified
	}
	return nil
}

// admit checks the quota and the queue for a new log. The caller has locked the
// account; the lock taken here lasts until the end of the transaction, so that
// simultaneous uploads are counted one after the other, whatever the instance.
//
// The quota is counted from the logs themselves. Deleting an account keeps its
// row and its tokens, so creating it again does not reset anything.
func (a *API) admit(ctx context.Context, tx pgx.Tx, account, size int64) error {
	// From the newest log to the oldest: the first one that does not fit along
	// with the new log must leave the period before the next upload.
	var wait *float64
	if err := tx.QueryRow(ctx, `WITH recent AS (
			SELECT l.received_at, row_number() OVER w AS n, sum(l.size_bytes) OVER w AS total
			FROM logs l JOIN tokens t ON t.id = l.token_id
			WHERE t.account_id = $1 AND l.received_at > now() - $4::bigint * interval '1 millisecond'
			WINDOW w AS (ORDER BY l.received_at DESC, l.id DESC))
		SELECT extract(epoch FROM max(received_at) + $4::bigint * interval '1 millisecond' - now())::float8
		FROM recent WHERE n >= $2::bigint OR total > $3::bigint`,
		account, a.config.UploadQuotaCount, a.config.UploadQuotaSize-size, a.config.UploadQuotaPeriod.Milliseconds()).Scan(&wait); err != nil {
		return err
	}
	if wait != nil {
		return retryLater{errUploadQuota, time.Duration(*wait * float64(time.Second))}
	}
	var total, own int
	if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE t.account_id = $1)
		FROM logs l JOIN tokens t ON t.id = l.token_id WHERE l.status IN ('pending', 'processing')`, account).Scan(&total, &own); err != nil {
		return err
	}
	switch {
	case own >= a.config.QueueMaxPerAccount:
		return retryLater{errAccountQueue, queueRetry}
	case total >= a.config.QueueMaxTotal:
		return retryLater{errQueue, queueRetry}
	}
	return nil
}

// extendDevice postpones the end of the device that has just sent a log.
func (a *API) extendDevice(ctx context.Context, tx pgx.Tx, j Token) error {
	_, err := tx.Exec(ctx, "UPDATE tokens SET expires_at = $2 WHERE id = $1 AND kind = 'device' AND "+activeToken,
		j.ID, time.Now().Add(a.config.DeviceDuration))
	return err
}

// checkDevices refuses one more device. Only sure if the account is locked.
func (a *API) checkDevices(ctx context.Context, e queryRower, account int64) error {
	var n int
	err := e.QueryRow(ctx, "SELECT count(*) FROM tokens WHERE account_id = $1 AND kind = 'device' AND "+activeToken, account).Scan(&n)
	if err == nil && n >= a.config.MaxDevices {
		return errDeviceLimit
	}
	return err
}

// Blocked accounts. The base keeps a keyed hash of the permanent GW2 identifier,
// apart from the account: the block survives its deletion, contains no name,
// and cannot be traced back to a player without the secret of the server.

const minHashSecret = 32 // characters

func keyedHash(secret []byte, text string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(text))
	return hex.EncodeToString(m.Sum(nil))
}

func accountHash(secret []byte, gw2ID string) string { return keyedHash(secret, "gw2-account|"+gw2ID) }

// hashSecretCheck is stored with each block, to notice another secret.
func hashSecretCheck(secret []byte) string { return keyedHash(secret, "secret-check") }

// checkHashSecret fails if some blocks were made with another secret: they
// would be silently ignored.
func checkHashSecret(ctx context.Context, e queryRower, secret []byte) error {
	var other bool
	err := e.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM account_blocks WHERE secret_check <> $1)", hashSecretCheck(secret)).Scan(&other)
	if err == nil && other {
		return errors.New("ACCOUNT_HASH_SECRET a changé : les comptes bloqués ne seraient plus reconnus. Remettre l'ancien secret, ou débloquer par leur numéro les comptes donnés par « account blocks »")
	}
	return err
}

func (a *API) refuseBlocked(ctx context.Context, e queryRower, gw2ID string) error {
	var blocked bool
	err := e.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM account_blocks WHERE account_hash = $1)", accountHash(a.config.AccountHashSecret, gw2ID)).Scan(&blocked)
	if err == nil && blocked {
		return errBlocked
	}
	return err
}

// inactiveToken explains why a token is refused. Blocking revokes every token:
// the PC program must learn that associating again is useless.
func (a *API) inactiveToken(r *http.Request) error {
	clear, ok := bearer(r)
	if !ok {
		return errInvalidToken
	}
	var gw2ID string
	err := a.db.QueryRow(r.Context(), "SELECT c.gw2_id FROM tokens t JOIN accounts c ON c.id = t.account_id WHERE t.secret_hash = $1", hashSecret(clear)).Scan(&gw2ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errInvalidToken
	}
	if err == nil {
		err = a.refuseBlocked(r.Context(), a.db, gw2ID)
	}
	if err == nil {
		err = errInvalidToken
	}
	return err
}

// blockAccount closes every access of an account and returns the number of the
// block. Mail address and password stay: unblocking gives the account back.
func (b *Database) blockAccount(ctx context.Context, secret []byte, name string) (number int64, err error) {
	err = pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		if err := checkHashSecret(ctx, tx, secret); err != nil {
			return err
		}
		var id int64
		var gw2ID string
		err := tx.QueryRow(ctx, "SELECT id, gw2_id FROM accounts WHERE name = $1 FOR UPDATE", name).Scan(&id, &gw2ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("aucun compte de ce nom (attendu : Nom.1234)")
		} else if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, "INSERT INTO account_blocks (account_hash, secret_check) VALUES ($1, $2) ON CONFLICT (account_hash) DO NOTHING RETURNING id",
			accountHash(secret, gw2ID), hashSecretCheck(secret)).Scan(&number)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("ce compte est déjà bloqué")
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE tokens SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL", id)
		return err
	})
	return
}

// unblockAccount takes a name, or the number of the block when the base no
// longer knows the name. The number works even if the secret was lost.
func (b *Database) unblockAccount(ctx context.Context, secret []byte, target string) error {
	condition, value := "id = $1", any(nil)
	if number, err := strconv.ParseInt(target, 10, 64); err == nil {
		value = number
	} else {
		var gw2ID string
		err := b.QueryRow(ctx, "SELECT gw2_id FROM accounts WHERE name = $1", target).Scan(&gw2ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("aucun compte de ce nom : donner le numéro du blocage, voir « account blocks »")
		} else if err != nil {
			return err
		}
		condition, value = "account_hash = $1", accountHash(secret, gw2ID)
	}
	r, err := b.Exec(ctx, "DELETE FROM account_blocks WHERE "+condition, value)
	if err == nil && r.RowsAffected() == 0 {
		err = errors.New("aucun blocage correspondant")
	}
	return err
}

// listBlocks gives one line per block: number, date, and name if still known.
func (b *Database) listBlocks(ctx context.Context, secret []byte) ([]string, error) {
	names := map[string]string{}
	if _, err := queryAll(ctx, b, func(l row) (_ struct{}, err error) {
		var gw2ID, name string
		err = l.Scan(&gw2ID, &name)
		names[accountHash(secret, gw2ID)] = name
		return
	}, "SELECT gw2_id, name FROM accounts WHERE name IS NOT NULL"); err != nil {
		return nil, err
	}
	return queryAll(ctx, b, func(l row) (string, error) {
		var number int64
		var hash string
		var at time.Time
		err := l.Scan(&number, &hash, &at)
		return fmt.Sprintf("%d\t%s\t%s", number, date(at), names[hash]), err
	}, "SELECT id, account_hash, blocked_at FROM account_blocks ORDER BY id")
}
