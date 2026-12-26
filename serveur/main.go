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
  historique jeton creer <joueur>   crée un jeton sans compte ni fin, affiché une seule fois
  historique jeton lister
  historique jeton revoquer <id>
  historique log relancer-echecs    remet en file les logs en échec
  historique compte detacher <nom>  retire adresse, mot de passe et clé d'un compte GW2 (Nom.1234)
                                    et ferme ses accès, pour un joueur qui a tout perdu`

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
	case commande == "jeton creer" && len(args) == 3:
	case commande == "jeton lister" && len(args) == 2:
	case commande == "jeton revoquer" && len(args) == 3:
	case commande == "log relancer-echecs" && len(args) == 2:
	case commande == "compte detacher" && len(args) == 3:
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
	case "jeton creer":
		j, clair, err := creerJeton(ctx, base, "admin", nil, mot(2), 0)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Jeton n° %d, affiché une seule fois :\n", j.ID)
		fmt.Println(clair)
		return nil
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
		}, `SELECT j.id, genre, j.nom, c.nom, cree_le, expire_le, revoque_le
			FROM jetons j LEFT JOIN comptes c ON c.id = j.compte_id ORDER BY j.id`)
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
		r, err := base.Exec(ctx, "UPDATE logs SET etat = $1, essais = 0, prochain_essai = now(), erreur = '' WHERE etat = $2", enAttente, echec)
		if err != nil {
			return err
		}
		fmt.Println(r.RowsAffected(), "log(s) remis en file")
		return nil
	case "compte detacher":
		if err := base.detacherNom(ctx, mot(2)); err != nil {
			return err
		}
		fmt.Println("Compte détaché : le joueur peut se connecter avec sa clé API et créer un nouveau compte vérifié.")
		return nil
	}
	return servir(config, base)
}

func servir(config Config, base *Base) error {
	ctx, arreter := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arreter()
	file := nouveauConvertisseur(base, config)
	if err := file.Nettoyer(); err != nil {
		return err
	}
	var attente sync.WaitGroup
	attente.Go(func() { file.Tourner(ctx) })

	api := nouvelleAPI(base, config, file)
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
