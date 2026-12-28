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

const usage = `Usage :
  historique serve                  lance le serveur
  historique token list
  historique token revoke <id>
  historique log retry-failed       remet en file les logs en échec
  historique account detach <nom>   retire adresse, mot de passe et clé d'un compte GW2 (Nom.1234)
                                    et ferme ses accès, pour un joueur qui a tout perdu
  historique account block <nom>    ferme les accès d'un compte GW2 (Nom.1234) et refuse inscription,
                                    connexion et envoi, même s'il est supprimé puis recréé
  historique account unblock <nom ou numéro>
  historique account blocks         liste les blocages : numéro, date, nom s'il est encore connu`

func main() {
	syscall.Umask(0o077) // logs hold account names
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		os.Exit(1)
	}
}

func run(args []string) error {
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
		return errors.New("commande inconnue\n" + usage)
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
			s += "\tcréé " + date(created)
			if expires != nil {
				s += "\texpire " + date(*expires)
			}
			if revoked != nil {
				s += "\trévoqué " + date(*revoked)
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
			return errors.New("numéro de jeton attendu")
		}
		return db.revokeToken(ctx, id)
	case "log retry-failed":
		r, err := db.Exec(ctx, "UPDATE logs SET status = $1, attempts = 0, next_attempt_at = now(), error = '' WHERE status = $2", statusPending, statusFailed)
		if err != nil {
			return err
		}
		fmt.Println(r.RowsAffected(), "log(s) remis en file")
		return nil
	case "account detach":
		if err := db.detachByName(ctx, word(2)); err != nil {
			return err
		}
		fmt.Println("Compte détaché : le joueur peut créer un nouveau compte vérifié, en prouvant son compte GW2 avec sa clé API.")
		return nil
	case "account block":
		number, err := db.blockAccount(ctx, config.AccountHashSecret, word(2))
		if err != nil {
			return err
		}
		fmt.Printf("Compte bloqué, blocage n° %d. Garder ce numéro : il permet de débloquer même si le nom est effacé.\n", number)
		return nil
	case "account unblock":
		if err := db.unblockAccount(ctx, config.AccountHashSecret, word(2)); err != nil {
			return err
		}
		fmt.Println("Compte débloqué. Ses anciens accès restent fermés : le joueur se connecte et associe ses PC de nouveau.")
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
