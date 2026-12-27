// Serveur d'historique : reçoit les logs arcdps, les convertit avec Elite
// Insights et donne l'historique des combats. Voir LISEZMOI.md.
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

const aide = `Usage :
  historique servir                 lance le serveur
  historique jeton lister
  historique jeton revoquer <id>
  historique log relancer-echecs    remet en file les logs en échec
  historique compte detacher <nom>  retire adresse, mot de passe et clé d'un compte GW2 (Nom.1234)
                                    et ferme ses accès, pour un joueur qui a tout perdu
  historique compte bloquer <nom>   ferme les accès d'un compte GW2 (Nom.1234) et refuse inscription,
                                    connexion et envoi, même s'il est supprimé puis recréé
  historique compte debloquer <nom ou numéro>
  historique compte bloques         liste les blocages : numéro, date, nom s'il est encore connu`

func main() {
	syscall.Umask(0o077) // les logs contiennent des noms de compte
	if err := executer(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		os.Exit(1)
	}
}

func executer(args []string) error {
	mot := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	commande := mot(0) + " " + mot(1)
	switch {
	case mot(0) == "servir" && len(args) == 1:
	case commande == "jeton lister" && len(args) == 2:
	case commande == "jeton revoquer" && len(args) == 3:
	case commande == "log relancer-echecs" && len(args) == 2:
	case commande == "compte detacher" && len(args) == 3:
	case commande == "compte bloquer" && len(args) == 3:
	case commande == "compte debloquer" && len(args) == 3:
	case commande == "compte bloques" && len(args) == 2:
	default:
		return errors.New("commande inconnue\n" + aide)
	}
	config, err := lireConfig()
	if err != nil {
		return err
	}
	ctx := context.Background()
	base, err := ouvrirBase(ctx, config.BD, config.Donnees)
	if err != nil {
		return err
	}
	defer base.Close()

	switch commande {
	case "jeton lister":
		lignes, err := lister(ctx, base, func(l ligne) (s string, err error) {
			var id int64
			var genre, nom string
			var compte *string
			var cree time.Time
			var expire, revoque *time.Time
			err = l.Scan(&id, &genre, &nom, &compte, &cree, &expire, &revoque)
			s = fmt.Sprintf("%d\t%s\t%s", id, genre, nom)
			if compte != nil {
				s += "\t" + *compte
			}
			s += "\tcréé " + date(cree)
			if expire != nil {
				s += "\texpire " + date(*expire)
			}
			if revoque != nil {
				s += "\trévoqué " + date(*revoque)
			}
			return
		}, `SELECT j.id, kind, j.name, c.name, created_at, expires_at, revoked_at
			FROM tokens j LEFT JOIN accounts c ON c.id = j.account_id ORDER BY j.id`)
		for _, l := range lignes {
			fmt.Println(l)
		}
		return err
	case "jeton revoquer":
		id, err := strconv.ParseInt(mot(2), 10, 64)
		if err != nil {
			return errors.New("numéro de jeton attendu")
		}
		return base.revoquerJeton(ctx, id)
	case "log relancer-echecs":
		r, err := base.Exec(ctx, "UPDATE logs SET status = $1, attempts = 0, next_attempt_at = now(), error = '' WHERE status = $2", enAttente, echec)
		if err != nil {
			return err
		}
		fmt.Println(r.RowsAffected(), "log(s) remis en file")
		return nil
	case "compte detacher":
		if err := base.detacherNom(ctx, mot(2)); err != nil {
			return err
		}
		fmt.Println("Compte détaché : le joueur peut créer un nouveau compte vérifié, en prouvant son compte GW2 avec sa clé API.")
		return nil
	case "compte bloquer":
		number, err := base.blockAccount(ctx, config.AccountHashSecret, mot(2))
		if err != nil {
			return err
		}
		fmt.Printf("Compte bloqué, blocage n° %d. Garder ce numéro : il permet de débloquer même si le nom est effacé.\n", number)
		return nil
	case "compte debloquer":
		if err := base.unblockAccount(ctx, config.AccountHashSecret, mot(2)); err != nil {
			return err
		}
		fmt.Println("Compte débloqué. Ses anciens accès restent fermés : le joueur se connecte et associe ses PC de nouveau.")
		return nil
	case "compte bloques":
		blocks, err := base.listBlocks(ctx, config.AccountHashSecret)
		for _, b := range blocks {
			fmt.Println(b)
		}
		return err
	}
	return servir(config, base)
}

func servir(config Config, base *Base) error {
	ctx, arreter := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arreter()
	if err := checkHashSecret(ctx, base, config.AccountHashSecret); err != nil {
		return err
	}
	file := nouveauConvertisseur(base, config)
	if err := file.Nettoyer(); err != nil {
		return err
	}
	var attente sync.WaitGroup
	attente.Go(func() { file.Tourner(ctx) })

	api := nouvelleAPI(base, config, file)
	attente.Go(func() { api.ensureInitialAccount(ctx) })
	serveur := &http.Server{
		Addr:              config.Ecoute,
		Handler:           api,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      6 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	attente.Go(func() {
		<-ctx.Done()
		fin, annuler := context.WithTimeout(context.Background(), 8*time.Second)
		defer annuler()
		serveur.Shutdown(fin)
	})
	slog.Info("serveur prêt", "ecoute", config.Ecoute)
	err := serveur.ListenAndServe()
	arreter()
	attente.Wait()
	api.facteur.Attendre()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
