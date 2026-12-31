package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"portail-gw2/serveur/evtc"
)

type API struct {
	db     *Database
	config Config
	queue  *Converter
	gw2    *gw2Client

	uploadLimit, ipLimit, gw2Limit             rateLimiter
	signinLimit, emailLimit, accountEmailLimit rateLimiter
	proofs                                     *proofHasher
	mailer                                     *mailer
	readings                                   chan struct{} // JSON files being read (details.go)
	freeSpace                                  func(directory string) (int64, error)
	http.Handler
}

func newAPI(b *Database, c Config, f *Converter) *API {
	a := &API{db: b, config: c, queue: f, gw2: newGW2Client(c.GW2API),
		proofs: newProofHasher(), mailer: newMailer(c.SMTP),
		readings: make(chan struct{}, 1), freeSpace: freeSpace}
	a.uploadLimit.number = c.UploadsPerMin
	a.ipLimit.number = c.RequestsPerIP
	// The official API allows 300 requests per minute and per IP; one sign-in makes two.
	a.gw2Limit.number = 100
	a.signinLimit.number = 10 // per email address or per account
	a.emailLimit.number, a.emailLimit.period = 3, 15*time.Minute
	// An account is not used to write to many addresses.
	a.accountEmailLimit.number, a.accountEmailLimit.period = 5, time.Hour
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", a.health)
	m.HandleFunc("POST /api/logs", a.requireScope(scopeUpload, a.receiveLog))
	m.HandleFunc("GET /api/logs/{id}", a.requireScope(scopeUpload, a.log))
	m.HandleFunc("GET /api/fights", a.public(a.fights))
	m.HandleFunc("GET /api/fights/{id}", a.public(a.fight))
	m.HandleFunc("GET /api/fights/{id}/details", a.public(a.details))
	m.HandleFunc("POST /api/challenges", a.rateLimited(a.challenge))
	m.HandleFunc("GET /api/tokens", a.requireScope(scopeManage, a.listTokens))
	m.HandleFunc("DELETE /api/tokens/{id}", a.requireScope(scopeManage, a.revoke))
	m.HandleFunc("POST /api/pairings", a.requireScope(scopeManage, a.rateLimited(a.createPairingCode)))
	m.HandleFunc("POST /api/pairings/preview", a.rateLimited(a.previewPairing))
	m.HandleFunc("POST /api/pairings/exchange", a.rateLimited(a.exchangePairingCode))
	m.HandleFunc("POST /api/membership", a.requireScope(scopeManage, a.rateLimited(a.membership)))
	m.HandleFunc("GET /api/account", a.requireScope(scopeManage, a.profile))
	m.HandleFunc("PUT /api/account/language", a.requireScope(scopeManage, a.setLanguage))
	m.HandleFunc("POST /api/email-links", a.rateLimited(a.requestAccount))
	m.HandleFunc("POST /api/email-links/preview", a.rateLimited(a.previewEmailLink))
	m.HandleFunc("POST /api/email-links/confirm", a.rateLimited(a.confirmEmailLink))
	m.HandleFunc("POST /api/sessions", a.rateLimited(a.signIn))
	m.HandleFunc("POST /api/password-resets", a.rateLimited(a.requestPasswordReset))
	m.HandleFunc("PUT /api/password", a.requireScope(scopeManage, a.rateLimited(a.changePassword)))
	m.HandleFunc("GET /api/vault", a.requireScope(scopeManage, a.readVault))
	m.HandleFunc("PUT /api/vault", a.requireScope(scopeManage, a.writeVault))
	m.HandleFunc("DELETE /api/vault", a.requireScope(scopeManage, a.eraseVault))
	m.HandleFunc("POST /api/account/deletion", a.requireScope(scopeManage, a.rateLimited(a.deleteAccount)))
	m.HandleFunc("GET /api/assignments", a.requireScope(scopeManage, a.assignments))
	m.HandleFunc("POST /api/assignments", a.requireScope(scopeManage, a.assign))
	a.Handler = a.withCommonHeaders(m)
	return a
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// writeErrorCode answers with a stable code, from which the site and the PC program choose
// their text. The message is in English, for diagnosis only. Codes: memoire/correspondances.md.
func writeErrorCode(w http.ResponseWriter, code int, name, message string) {
	writeJSON(w, code, map[string]string{"code": name, "message": message})
}

func (a *API) internalError(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil {
		slog.Error("request", "path", r.URL.Path, "error", err)
	}
	writeErrorCode(w, http.StatusInternalServerError, "internal_error", "internal error")
}

// refusal is an expected error, sent to the client with its code.
type refusal struct {
	status        int
	name, message string
}

func (e refusal) Error() string { return e.message }

var errInvalidToken = refusal{http.StatusUnauthorized, "invalid_token", "missing, unknown, expired or revoked token"}

// fail answers an error: an expected refusal, or an internal error to log.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	var e refusal
	if !errors.As(err, &e) {
		a.internalError(w, r, err)
		return
	}
	var later retryLater
	if errors.As(err, &later) {
		w.Header().Set("Retry-After", later.seconds())
	}
	if e.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeErrorCode(w, e.status, e.name, e.message)
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) { r.code = code; r.ResponseWriter.WriteHeader(code) }

// Unwrap lets http.MaxBytesReader close the connection of an upload that is too large.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// withCommonHeaders sets the headers, handles CORS and keeps the log. Neither the
// "?…" part of the address nor the headers are written there.
func (a *API) withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Robots-Tag", "noindex") // fights hold character names
		h.Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		allowed := origin != "" && slices.Contains(a.config.Origins, origin)
		if allowed {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Expose-Headers", "Retry-After")
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if allowed {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "600")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		recorder := &statusRecorder{w, http.StatusOK}
		next.ServeHTTP(recorder, r)
		if r.URL.Path != "/api/health" {
			slog.Info("request", "method", r.Method, "path", r.URL.Path, "code", recorder.code,
				"duration_ms", time.Since(start).Milliseconds())
		}
	})
}

type tokenContextKey struct{}

func tokenFrom(r *http.Request) Token { return r.Context().Value(tokenContextKey{}).(Token) }

func bearer(r *http.Request) (clear string, ok bool) {
	scheme, clear, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	return clear, strings.EqualFold(scheme, "Bearer") && clear != ""
}

// readToken returns the token of the request, if it has an active one.
func (a *API) readToken(r *http.Request) (Token, bool, error) {
	clear, ok := bearer(r)
	if !ok {
		return Token{}, false, nil
	}
	return a.db.checkToken(r.Context(), clear)
}

// public serves everybody. The token is optional: missing, unknown, expired or
// revoked, it makes the reader a visitor, the zero Token, and is never refused.
func (a *API) public(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The answer depends on the reader: see Player.seenBy.
		w.Header().Add("Vary", "Authorization")
		j, valid, err := a.readToken(r)
		if err != nil {
			a.internalError(w, r, err)
			return
		}
		if !valid {
			j = Token{}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), tokenContextKey{}, j)))
	}
}

func (a *API) requireScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		j, valid, err := a.readToken(r)
		if err != nil {
			a.internalError(w, r, err)
			return
		}
		if !valid {
			a.fail(w, r, a.inactiveToken(r))
			return
		}
		if !j.allows(scope) {
			writeErrorCode(w, http.StatusForbidden, "insufficient_scope", "this token does not allow this action")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), tokenContextKey{}, j)))
	}
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	var n int
	if err := a.db.QueryRow(r.Context(), "SELECT count(*) FROM (SELECT 1 FROM logs LIMIT 1)").Scan(&n); err != nil {
		slog.Error("health check", "error", err)
		writeErrorCode(w, http.StatusServiceUnavailable, "database_unavailable", "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// receiveLog takes the log as it is in the body of the request. No file name
// is asked from the client: the type is deduced from the content.
func (a *API) receiveLog(w http.ResponseWriter, r *http.Request) {
	tokenID := tokenFrom(r).ID
	// Per account: associating more devices does not raise the limit.
	if !a.allowRate(w, &a.uploadLimit, strconv.FormatInt(*tokenFrom(r).Account, 10)) {
		return
	}
	if err := mayUpload(tokenFrom(r)); err != nil {
		a.fail(w, r, err)
		return
	}
	if r.ContentLength > a.config.MaxSize {
		writeErrorCode(w, http.StatusRequestEntityTooLarge, "log_too_large", "log too large")
		return
	}
	if err := a.checkStorage(); err != nil {
		a.fail(w, r, err)
		return
	}
	tmp, err := os.CreateTemp(filepath.Join(a.db.folder, "tmp"), "envoi-")
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, h), http.MaxBytesReader(w, r.Body, a.config.MaxSize))
	if err != nil {
		var tooBig *http.MaxBytesError
		var diskError *os.PathError
		switch {
		case errors.As(err, &tooBig):
			writeErrorCode(w, http.StatusRequestEntityTooLarge, "log_too_large", "log too large")
		case errors.As(err, &diskError):
			a.internalError(w, r, err)
		default:
			writeErrorCode(w, http.StatusBadRequest, "upload_interrupted", "upload interrupted")
		}
		return
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		a.internalError(w, r, err)
		return
	}
	sha := hex.EncodeToString(h.Sum(nil))
	if a.alreadyReceived(w, r, sha) {
		return
	}
	extension, err := evtc.Check(tmp.Name(), a.config.MaxRawSize)
	if errors.Is(err, evtc.ErrInvalid) {
		writeErrorCode(w, http.StatusUnprocessableEntity, "invalid_log", err.Error())
		return
	} else if err != nil {
		a.internalError(w, r, err)
		return
	}
	// The file is moved between the insertion and the commit: a refused log
	// leaves nothing on the disk, and a crash leaves at worst an orphan file,
	// never a recorded log without its file.
	path := logPath(sha, extension)
	var id int64
	err = pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		if err := a.lockSender(r.Context(), tx, tokenFrom(r)); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock($1)", queueLock); err != nil {
			return err
		}
		// Received in the meantime: it takes no more room, whatever the quota.
		var known bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM logs WHERE sha256 = $1)", sha).Scan(&known); err != nil {
			return err
		}
		if known {
			return pgx.ErrNoRows
		}
		if err := a.admit(r.Context(), tx, *tokenFrom(r).Account, size); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `INSERT INTO logs (sha256, path, size_bytes, token_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT (sha256) DO NOTHING RETURNING id`,
			sha, path, size, tokenID).Scan(&id); err != nil {
			return err
		}
		if err := a.recordUpload(r.Context(), tx, id, tokenFrom(r)); err != nil {
			return err
		}
		return a.db.moveIntoPlace(tmp.Name(), path)
	})
	if errors.Is(err, pgx.ErrNoRows) { // same log sent twice at the same time
		if !a.alreadyReceived(w, r, sha) {
			a.internalError(w, r, errors.New("duplicate log not found"))
		}
		return
	} else if err != nil {
		a.fail(w, r, err)
		return
	}
	a.queue.Wake()
	writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": statusPending, "duplicate": false})
}

// alreadyReceived answers if this file is known, after recording this new upload:
// the fight can thus also belong to the guild of this player.
func (a *API) alreadyReceived(w http.ResponseWriter, r *http.Request, sha string) bool {
	var id int64
	var status string
	err := pgx.BeginFunc(r.Context(), a.db, func(tx pgx.Tx) error {
		if err := a.lockSender(r.Context(), tx, tokenFrom(r)); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), "SELECT id, status FROM logs WHERE sha256 = $1", sha).Scan(&id, &status); err != nil {
			return err
		}
		return a.recordUpload(r.Context(), tx, id, tokenFrom(r))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	} else if err != nil {
		a.fail(w, r, err)
		return true
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": status, "duplicate": true})
	return true
}

func (a *API) log(w http.ResponseWriter, r *http.Request) {
	var l struct {
		ID         int64  `json:"id"`
		Status     string `json:"status"`
		ReceivedAt string `json:"received_at"`
		Attempts   int    `json:"attempts"`
		Error      string `json:"error,omitempty"`
		FightID    *int64 `json:"fight_id"`
	}
	// A device follows only the logs it sent, a site session those of its account.
	// Fights are public, their logs are not.
	j := tokenFrom(r)
	var received time.Time
	err := a.db.QueryRow(r.Context(), `SELECT id, status, received_at, attempts, error, fight_id FROM logs
		WHERE id = $1 AND (token_id = $2 OR $3 AND
			EXISTS (SELECT 1 FROM uploads WHERE log_id = logs.id AND account_id = $4))`,
		pathID(r), j.ID, j.isSiteSession(), j.Account).
		Scan(&l.ID, &l.Status, &received, &l.Attempts, &l.Error, &l.FightID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErrorCode(w, http.StatusNotFound, "log_not_found", "unknown log")
		return
	} else if err != nil {
		a.internalError(w, r, err)
		return
	}
	l.ReceivedAt = date(received)
	writeJSON(w, http.StatusOK, l)
}

// pathID returns 0, which never exists, if the address has no number.
func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func (a *API) fight(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), pathID(r)
	c, err := a.readableFight(ctx, id)
	if err == nil {
		c.Players, err = queryAll(ctx, a.db, func(l row) (j Player, err error) {
			err = l.Scan(&j.AccountName, &j.CharacterName, &j.Specialization, &j.Subgroup)
			return j.seenBy(tokenFrom(r)), err
		}, "SELECT account_name, character_name, specialization, subgroup FROM players WHERE fight_id = $1 ORDER BY subgroup, id", id)
	}
	if err == nil {
		c.Logs, err = queryAll(ctx, a.db, func(l row) (n int64, err error) {
			err = l.Scan(&n)
			return
		}, "SELECT id FROM logs WHERE fight_id = $1 ORDER BY id", id)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func queryAll[T any](ctx context.Context, b *Database, read func(row) (T, error), query string, args ...any) ([]T, error) {
	rows, err := b.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []T{}
	for rows.Next() {
		v, err := read(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

// fights lists the fights, from the most recent to the oldest.
func (a *API) fights(w http.ResponseWriter, r *http.Request) {
	condition, args, page, perPage, err := parseFilters(r.URL.Query())
	if err != nil {
		writeErrorCode(w, http.StatusBadRequest, "invalid_parameter", err.Error())
		return
	}
	var total int
	if err := a.db.QueryRow(r.Context(), "SELECT count(*) FROM fights WHERE "+condition, args...).Scan(&total); err != nil {
		a.internalError(w, r, err)
		return
	}
	list, err := queryAll(r.Context(), a.db, readFight,
		"SELECT "+fightColumns+" FROM fights WHERE "+condition+fmt.Sprintf(" ORDER BY started_at DESC, id DESC LIMIT %d OFFSET %d", perPage, (page-1)*perPage), args...)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "page": page, "per_page": perPage, "fights": list})
}

func parseFilters(q url.Values) (condition string, args []any, page, perPage int, err error) {
	conditions := []string{"true"}
	add := func(condition string, v any) {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf(condition, len(args)))
	}
	number := func(name string, fallback, max int) int {
		if !q.Has(name) {
			return fallback
		}
		n, e := strconv.Atoi(q.Get(name))
		if e != nil || n < 1 || n > max {
			err = errors.New("invalid parameter " + name)
		}
		return n
	}
	page, perPage = number("page", 1, 1_000_000), number("per_page", 25, 100)
	// boss can be repeated: a guide page may have several identifiers.
	if boss := q["boss"]; len(boss) > 20 {
		err = errors.New("too many values for parameter boss")
	} else if len(boss) > 0 {
		ids := make([]int32, len(boss))
		for i, v := range boss {
			n, e := strconv.ParseInt(v, 10, 32)
			if e != nil {
				err = errors.New("invalid parameter boss")
			}
			ids[i] = int32(n)
		}
		add("boss_id = ANY($%d)", ids)
	}
	if v := q.Get("result"); v != "" {
		if v != "down" && v != "try" {
			err = errors.New("invalid parameter result: down or try expected")
		}
		add("result = $%d", v)
	}
	// "from" is inclusive, "to" is exclusive.
	for name, operator := range map[string]string{"from": ">=", "to": "<"} {
		if v := q.Get(name); v != "" {
			t, e := time.Parse(time.RFC3339, v)
			if e != nil {
				t, e = time.Parse(time.DateOnly, v)
			}
			if e != nil {
				err = errors.New("invalid parameter " + name + ": YYYY-MM-DD or RFC 3339 date expected")
			}
			add("started_at "+operator+" $%d", t)
		}
	}
	return strings.Join(conditions, " AND "), args, page, perPage, err
}
