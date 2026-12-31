// History server: receives arcdps logs, converts them with Elite
// Insights and serves the fight history. See LISEZMOI.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

func main() {
	syscall.Umask(0o077) // logs hold account names
	args := os.Args[1:]
	language := commandLanguage()
	err := run(args, language)
	if err == nil {
		return
	}
	// The errors of the server itself go to its log, in English like the rest of it.
	if len(args) == 1 && args[0] == "serve" {
		slog.Error("server stopped", "cause", err)
	} else {
		fmt.Fprintln(os.Stderr, localize(language, wrapError(err, "cli.error")))
	}
	os.Exit(1)
}

// run executes a command. What it prints is in the given language.
func run(args []string, language string) error {
	word := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	command := word(0) + " " + word(1)
	switch {
	case word(0) == "serve" && len(args) == 1:
	case command == "token list" && len(args) == 2:
	case command == "token revoke" && len(args) == 3:
	case command == "log retry-failed" && len(args) == 2:
	case command == "account detach" && len(args) == 3:
	case command == "account block" && len(args) == 3:
	case command == "account unblock" && len(args) == 3:
	case command == "account blocks" && len(args) == 2:
	default:
		return wrapError(newError("cli.usage"), "cli.error.unknownCommand")
	}
	config, err := readConfig()
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := openDatabase(ctx, config.DatabaseURL, config.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()

	switch command {
	case "token list":
		lines, err := queryAll(ctx, db, func(l row) (s string, err error) {
			var id int64
			var kind, name string
			var account *string
			var created time.Time
			var expires, revoked *time.Time
			err = l.Scan(&id, &kind, &name, &account, &created, &expires, &revoked)
			s = fmt.Sprintf("%d\t%s\t%s", id, kind, name)
			if account != nil {
				s += "\t" + *account
			}
			s += "\t" + translate(language, "cli.token.created", "date", date(created))
			if expires != nil {
				s += "\t" + translate(language, "cli.token.expires", "date", date(*expires))
			}
			if revoked != nil {
				s += "\t" + translate(language, "cli.token.revoked", "date", date(*revoked))
			}
			return
		}, `SELECT j.id, kind, j.name, c.name, created_at, expires_at, revoked_at
			FROM tokens j LEFT JOIN accounts c ON c.id = j.account_id ORDER BY j.id`)
		for _, l := range lines {
			fmt.Println(l)
		}
		return err
	case "token revoke":
		id, err := strconv.ParseInt(word(2), 10, 64)
		if err != nil {
			return newError("cli.error.tokenNumber")
		}
		return db.revokeToken(ctx, id)
	case "log retry-failed":
		r, err := db.Exec(ctx, "UPDATE logs SET status = $1, attempts = 0, next_attempt_at = now(), error = '' WHERE status = $2", statusPending, statusFailed)
		if err != nil {
			return err
		}
		fmt.Println(translate(language, "cli.log.requeued", "count", strconv.FormatInt(r.RowsAffected(), 10)))
		return nil
	case "account detach":
		if err := db.detachByName(ctx, word(2)); err != nil {
			return err
		}
		fmt.Println(translate(language, "cli.account.detached"))
		return nil
	case "account block":
		number, err := db.blockAccount(ctx, config.AccountHashSecret, word(2))
		if err != nil {
			return err
		}
		fmt.Println(translate(language, "cli.account.blocked", "number", strconv.FormatInt(number, 10)))
		return nil
	case "account unblock":
		if err := db.unblockAccount(ctx, config.AccountHashSecret, word(2)); err != nil {
			return err
		}
		fmt.Println(translate(language, "cli.account.unblocked"))
		return nil
	case "account blocks":
		blocks, err := db.listBlocks(ctx, config.AccountHashSecret)
		for _, b := range blocks {
			fmt.Println(b)
		}
		return err
	}
	return serve(config, db)
}

func serve(config Config, db *Database) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := checkHashSecret(ctx, db, config.AccountHashSecret); err != nil {
		return err
	}
	queue := newConverter(db, config)
	if err := queue.CleanUp(); err != nil {
		return err
	}
	var waiting sync.WaitGroup
	waiting.Go(func() { queue.Run(ctx) })

	api := newAPI(db, config, queue)
	waiting.Go(func() { api.ensureInitialAccount(ctx) })
	server := &http.Server{
		Addr:              config.ListenAddr,
		Handler:           api,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      6 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	waiting.Go(func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		server.Shutdown(end)
	})
	slog.Info("server ready", "address", config.ListenAddr)
	err := server.ListenAndServe()
	stop()
	waiting.Wait()
	api.mailer.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
