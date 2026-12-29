package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// Converter processes the queue, one log at a time per server instance: Elite
// Insights already uses several cores and a lot of memory.
//
// Each log is taken with a short lease, renewed during the conversion. If the
// instance stops abruptly, the lease expires and another one takes the log over.
type Converter struct {
	db     *Database
	config Config
	wake   chan struct{}
}

func newConverter(b *Database, c Config) *Converter {
	return &Converter{b, c, make(chan struct{}, 1)}
}

// Wake signals a new log, without ever blocking.
func (c *Converter) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// permanentError: trying again would give the same result.
type permanentError struct{ error }

type job struct {
	id               int64
	sha, path, lease string
	attempts         int
}

var errLeaseLost = errors.New("log taken over by another instance")

// CleanUp removes the temporary files left by an abrupt stop, without touching
// the recent ones of another server instance.
func (c *Converter) CleanUp() error {
	d := c.db.absolutePath("tmp")
	entries, err := os.ReadDir(d)
	for _, e := range entries {
		if i, errInfo := e.Info(); errInfo == nil && time.Since(i.ModTime()) > time.Hour+2*c.config.EITimeout {
			err = errors.Join(err, os.RemoveAll(filepath.Join(d, e.Name())))
		}
	}
	return err
}

// Run processes the queue until the server stops.
func (c *Converter) Run(ctx context.Context) {
	// Reads the database again from time to time: delayed attempts, expired
	// leases, logs received by another instance or relaunched from the command line.
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		t, err := c.take(ctx)
		if err == nil {
			c.process(ctx, t)
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			slog.Error("conversion queue", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-c.wake:
		case <-tick.C:
		}
	}
}

func (c *Converter) take(ctx context.Context) (t job, err error) {
	// A log interrupted at every attempt probably brings the server down.
	if _, err = c.db.Exec(ctx, `UPDATE logs SET status = $1, error = 'conversion interrupted', lease = NULL, lease_expires_at = NULL
		WHERE status = $2 AND lease_expires_at < now() AND attempts >= $3`, statusFailed, statusProcessing, c.config.MaxAttempts); err != nil {
		return
	}
	t.lease = newSecret("")
	// Each account in turn, the one served longest ago first; within an account,
	// in order of arrival. The turns are in the base and chosen one at a time, so
	// they hold for all the instances of the server.
	err = pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", turnLock); err != nil {
			return err
		}
		var account int64
		if err := tx.QueryRow(ctx, `SELECT l.id, coalesce(t.account_id, 0) FROM logs l JOIN tokens t ON t.id = l.token_id
			LEFT JOIN conversion_turns c ON c.account_id = coalesce(t.account_id, 0)
			WHERE (l.status = $1 AND l.next_attempt_at <= now()) OR (l.status = $2 AND l.lease_expires_at < now())
			ORDER BY c.turn NULLS FIRST, l.id LIMIT 1 FOR UPDATE OF l SKIP LOCKED`, statusPending, statusProcessing).Scan(&t.id, &account); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO conversion_turns (account_id, turn) VALUES ($1, nextval('conversion_turn_seq'))
			ON CONFLICT (account_id) DO UPDATE SET turn = excluded.turn`, account); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE logs SET status = $1, attempts = attempts + 1, lease = $2, lease_expires_at = now() + $3::bigint * interval '1 millisecond'
			WHERE id = $4 RETURNING sha256, path, attempts`,
			statusProcessing, t.lease, c.config.Lease.Milliseconds(), t.id).Scan(&t.sha, &t.path, &t.attempts)
	})
	return
}

// keepLease renews the lease and interrupts the conversion if it is lost.
func (c *Converter) keepLease(ctx context.Context, t job, giveUp context.CancelCauseFunc) {
	tick := time.NewTicker(c.config.Lease / 3)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r, err := c.db.Exec(ctx, `UPDATE logs SET lease_expires_at = now() + $1::bigint * interval '1 millisecond'
				WHERE id = $2 AND lease = $3`, c.config.Lease.Milliseconds(), t.id, t.lease)
			if err == nil && r.RowsAffected() == 0 {
				giveUp(errLeaseLost)
				return
			}
		}
	}
}

func (c *Converter) process(ctx context.Context, t job) {
	start := time.Now()
	ctxLease, giveUp := context.WithCancelCause(ctx)
	go c.keepLease(ctxLease, t, giveUp)
	err := c.convert(ctxLease, t)
	lost := errors.Is(err, errLeaseLost) || err != nil && errors.Is(context.Cause(ctxLease), errLeaseLost)
	giveUp(nil)
	duration := time.Since(start).Milliseconds()
	if err == nil {
		slog.Info("log converted", "log", t.id, "duration_ms", duration)
		return
	}
	if lost {
		slog.Warn("log left to another instance", "log", t.id)
		return
	}

	// Written even while the server is stopping.
	ctxEnd, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	release := func(state, message string, wait time.Duration, refunded int) {
		if _, err := c.db.Exec(ctxEnd, `UPDATE logs SET status = $1, error = $2, attempts = attempts - $3,
			next_attempt_at = now() + $4::bigint * interval '1 millisecond', lease = NULL, lease_expires_at = NULL
			WHERE id = $5 AND lease = $6`, state, message, refunded, wait.Milliseconds(), t.id, t.lease); err != nil {
			slog.Error("log status not saved", "log", t.id, "error", err)
		}
	}
	var permanent permanentError
	switch {
	case ctx.Err() != nil: // stop requested: the attempt does not count
		release(statusPending, "", 0, 1)
	case errors.As(err, &permanent) || t.attempts >= c.config.MaxAttempts:
		slog.Warn("conversion given up", "log", t.id, "attempts", t.attempts, "error", err)
		release(statusFailed, err.Error(), 0, 0)
	default:
		slog.Warn("conversion to be retried", "log", t.id, "attempts", t.attempts, "error", err)
		release(statusPending, err.Error(), c.config.RetryDelay*time.Duration(t.attempts), 0)
	}
}

func (c *Converter) convert(ctx context.Context, t job) error {
	folder, err := os.MkdirTemp(filepath.Join(c.db.folder, "tmp"), "job-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)

	raw, err := c.runEI(ctx, t, folder)
	if err != nil {
		return err
	}
	summary, clean, err := summarize(raw)
	if err != nil {
		return permanentError{err}
	}
	temporary := filepath.Join(folder, "final.json.gz")
	if err := writeGzip(temporary, clean); err != nil {
		return err
	}
	if err := c.db.moveIntoPlace(temporary, jsonPath(t.sha)); err != nil {
		return err
	}
	return c.db.saveFight(ctx, t, summary, c.config.Tolerance)
}

// configEI: no upload to dps.report nor Wingman, and no HTML report, which
// nothing serves yet. The original log allows producing it later.
const configEI = `SaveAtOut=false
OutLocation=%s
SaveOutHTML=false
SaveOutCSV=false
SaveOutJSON=true
IndentJSON=false
CompressRaw=false
SaveOutTrace=false
ParseCombatReplay=true
UploadToDPSReports=false
UploadToWingman=false
SendEmbedToWebhook=false
SendSimpleMessageToWebhook=false
`

func (c *Converter) runEI(ctx context.Context, t job, folder string) ([]byte, error) {
	output := filepath.Join(folder, "output")
	if err := os.Mkdir(output, 0o700); err != nil {
		return nil, err
	}
	conf := filepath.Join(folder, "ei.conf")
	if err := os.WriteFile(conf, fmt.Appendf(nil, configEI, output), 0o600); err != nil {
		return nil, err
	}
	// A copy: EI never touches the stored log.
	logCopy := filepath.Join(folder, "log"+filepath.Ext(t.path))
	if err := copyFile(c.db.absolutePath(t.path), logCopy); err != nil {
		return nil, err
	}

	ctxEI, cancel := context.WithTimeout(ctx, c.config.EITimeout)
	defer cancel()
	args := append(append([]string{}, c.config.EICommand[1:]...), "-c", conf, logCopy)
	cmd := exec.CommandContext(ctxEI, c.config.EICommand[0], args...)
	cmd.Dir = folder
	// EI only receives what it needs: neither the database access nor the mail one.
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(v, "=")
		if slices.Contains([]string{"PATH", "HOME", "TMPDIR", "LANG", "TZ"}, name) || strings.HasPrefix(name, "DOTNET_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	// A process group of its own, to stop the children of EI too.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	text := &cappedBuffer{max: 4 << 20}
	cmd.Stdout = text
	cmd.Stderr = text
	errLaunch := cmd.Run()
	if ctxEI.Err() != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("conversion stopped after %s", c.config.EITimeout)
	}

	// The exit code of EI is 0 even on failure: only the line
	// "Processed - {…}" is to be trusted.
	result, found := readResult(text.Bytes())
	if !found {
		if errLaunch != nil {
			return nil, fmt.Errorf("Elite Insights gave no result (%w)", errLaunch)
		}
		return nil, errors.New("Elite Insights gave no result")
	}
	if !result.Parsed {
		err := fmt.Errorf("Elite Insights refused the log (%s)", result.Reason)
		// Setting covers in particular fights that are too short.
		if result.Reason == "FileContent" || result.Reason == "Setting" {
			return nil, permanentError{err}
		}
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(output, "*.json"))
	if len(files) != 1 {
		return nil, fmt.Errorf("%d JSON files produced instead of one", len(files))
	}
	return os.ReadFile(files[0])
}

type resultEI struct {
	Parsed bool   `json:"parsed"`
	Reason string `json:"reason"`
}

func readResult(output []byte) (r resultEI, found bool) {
	s := bufio.NewScanner(bytes.NewReader(output))
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		if _, object, ok := strings.Cut(s.Text(), "Processed - "); ok {
			found = json.Unmarshal([]byte(object), &r) == nil
		}
	}
	return
}

// cappedBuffer keeps the end of the EI output, where the result is.
type cappedBuffer struct {
	bytes.Buffer
	max int
}

func (t *cappedBuffer) Write(p []byte) (int, error) {
	if excess := t.Len() + len(p) - t.max; excess > 0 {
		t.Next(excess)
	}
	return t.Buffer.Write(p)
}

func copyFile(source, destination string) error {
	e, err := os.Open(source)
	if err != nil {
		return err
	}
	defer e.Close()
	s, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(s, e)
	return errors.Join(err, s.Close())
}

func writeGzip(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	_, err = z.Write(content)
	return errors.Join(err, z.Close(), f.Sync(), f.Close())
}
