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
	base   *Base
	config Config
	file   *Convertisseur
	gw2    *clientGW2

	limiteEnvois, limiteIP, limiteGW2                        limites
	limiteConnexions, limiteCourriels, limiteCourrielsCompte limites
	preuves                                                  *preuves
	facteur                                                  *facteur
	lectures                                                 chan struct{} // JSON en cours de lecture (details.go)
	freeSpace                                                func(directory string) (int64, error)
	http.Handler
}

func nouvelleAPI(b *Base, c Config, f *Convertisseur) *API {
	a := &API{base: b, config: c, file: f, gw2: nouveauClientGW2(c.APIGW2),
		preuves: nouvellesPreuves(), facteur: nouveauFacteur(c.SMTP),
		lectures: make(chan struct{}, 1), freeSpace: freeSpace}
	a.limiteEnvois.nombre = c.EnvoisParMin
	a.limiteIP.nombre = c.DemandesParIP
	// L'API officielle admet 300 demandes par minute et par IP ; une connexion en fait deux.
	a.limiteGW2.nombre = 100
	a.limiteConnexions.nombre = 10 // par adresse mail ou par compte
	a.limiteCourriels.nombre, a.limiteCourriels.periode = 3, 15*time.Minute
	// Un compte ne sert pas à écrire à beaucoup d'adresses.
	a.limiteCourrielsCompte.nombre, a.limiteCourrielsCompte.periode = 5, time.Hour
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", a.sante)
	m.HandleFunc("POST /api/logs", a.protege(envoi, a.envoyer))
	m.HandleFunc("GET /api/logs/{id}", a.protege(envoi, a.log))
	m.HandleFunc("GET /api/fights", a.public(a.combats))
	m.HandleFunc("GET /api/fights/{id}", a.public(a.combat))
	m.HandleFunc("GET /api/fights/{id}/details", a.public(a.details))
	m.HandleFunc("POST /api/challenges", a.limite(a.defi))
	m.HandleFunc("GET /api/tokens", a.protege(gestion, a.jetons))
	m.HandleFunc("DELETE /api/tokens/{id}", a.protege(gestion, a.revoquer))
	m.HandleFunc("POST /api/pairings", a.protege(gestion, a.limite(a.associer)))
	m.HandleFunc("POST /api/pairings/preview", a.limite(a.apercu))
	m.HandleFunc("POST /api/pairings/exchange", a.limite(a.echanger))
	m.HandleFunc("POST /api/membership", a.protege(gestion, a.limite(a.appartenance)))
	m.HandleFunc("GET /api/account", a.protege(gestion, a.profil))
	m.HandleFunc("POST /api/email-links", a.limite(a.demanderCompte))
	m.HandleFunc("POST /api/email-links/preview", a.limite(a.apercuLien))
	m.HandleFunc("POST /api/email-links/confirm", a.limite(a.confirmer))
	m.HandleFunc("POST /api/sessions", a.limite(a.entrer))
	m.HandleFunc("POST /api/password-resets", a.limite(a.oublier))
	m.HandleFunc("PUT /api/password", a.protege(gestion, a.limite(a.changerMotDePasse)))
	m.HandleFunc("GET /api/vault", a.protege(gestion, a.lireCoffre))
	m.HandleFunc("PUT /api/vault", a.protege(gestion, a.ecrireCoffre))
	m.HandleFunc("DELETE /api/vault", a.protege(gestion, a.effacerCoffre))
	m.HandleFunc("POST /api/account/deletion", a.protege(gestion, a.limite(a.supprimer)))
	m.HandleFunc("GET /api/assignments", a.protege(gestion, a.classements))
	m.HandleFunc("POST /api/assignments", a.protege(gestion, a.classer))
	a.Handler = a.commun(m)
	return a
}

func repondre(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// erreurCode answers with a stable code, from which the site and the PC program choose
// their text. The message is in English, for diagnosis only. Codes: memoire/correspondances.md.
func erreurCode(w http.ResponseWriter, code int, nom, message string) {
	repondre(w, code, map[string]string{"code": nom, "message": message})
}

func (a *API) interne(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil {
		slog.Error("requête", "chemin", r.URL.Path, "erreur", err)
	}
	erreurCode(w, http.StatusInternalServerError, "internal_error", "internal error")
}

// refus is an expected error, sent to the client with its code.
type refus struct {
	statut       int
	nom, message string
}

func (e refus) Error() string { return e.message }

var errJeton = refus{http.StatusUnauthorized, "invalid_token", "missing, unknown, expired or revoked token"}

// echec répond à une erreur : refus prévu, ou erreur interne à journaliser.
func (a *API) echec(w http.ResponseWriter, r *http.Request, err error) {
	var e refus
	if !errors.As(err, &e) {
		a.interne(w, r, err)
		return
	}
	var later retryLater
	if errors.As(err, &later) {
		w.Header().Set("Retry-After", later.seconds())
	}
	if e.statut == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	erreurCode(w, e.statut, e.nom, e.message)
}

type reponse struct {
	http.ResponseWriter
	code int
}

func (r *reponse) WriteHeader(code int) { r.code = code; r.ResponseWriter.WriteHeader(code) }

// Unwrap laisse http.MaxBytesReader fermer la connexion d'un envoi trop gros.
func (r *reponse) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// commun pose les en-têtes, traite CORS et tient le journal. Ni la partie
// « ?… » de l'adresse ni les en-têtes n'y sont écrits.
func (a *API) commun(suite http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		debut := time.Now()
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Robots-Tag", "noindex") // fights hold character names
		h.Add("Vary", "Origin")
		origine := r.Header.Get("Origin")
		permise := origine != "" && slices.Contains(a.config.Origines, origine)
		if permise {
			h.Set("Access-Control-Allow-Origin", origine)
			h.Set("Access-Control-Expose-Headers", "Retry-After")
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if permise {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "600")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		rep := &reponse{w, http.StatusOK}
		suite.ServeHTTP(rep, r)
		if r.URL.Path != "/api/health" {
			slog.Info("requête", "methode", r.Method, "chemin", r.URL.Path, "code", rep.code,
				"duree_ms", time.Since(debut).Milliseconds())
		}
	})
}

type cleJeton struct{}

func jetonDe(r *http.Request) Jeton { return r.Context().Value(cleJeton{}).(Jeton) }

func bearer(r *http.Request) (clear string, ok bool) {
	scheme, clear, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	return clear, strings.EqualFold(scheme, "Bearer") && clear != ""
}

// readToken returns the token of the request, if it has an active one.
func (a *API) readToken(r *http.Request) (Jeton, bool, error) {
	clear, ok := bearer(r)
	if !ok {
		return Jeton{}, false, nil
	}
	return a.base.verifierJeton(r.Context(), clear)
}

// public serves everybody. The token is optional: missing, unknown, expired or
// revoked, it makes the reader a visitor, the zero Jeton, and is never refused.
func (a *API) public(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The answer depends on the reader: see Joueur.seenBy.
		w.Header().Add("Vary", "Authorization")
		j, valid, err := a.readToken(r)
		if err != nil {
			a.interne(w, r, err)
			return
		}
		if !valid {
			j = Jeton{}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), cleJeton{}, j)))
	}
}

func (a *API) protege(portee string, suite http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		j, valide, err := a.readToken(r)
		if err != nil {
			a.interne(w, r, err)
			return
		}
		if !valide {
			a.echec(w, r, a.inactiveToken(r))
			return
		}
		if !j.permet(portee) {
			erreurCode(w, http.StatusForbidden, "insufficient_scope", "this token does not allow this action")
			return
		}
		suite(w, r.WithContext(context.WithValue(r.Context(), cleJeton{}, j)))
	}
}

func (a *API) sante(w http.ResponseWriter, r *http.Request) {
	var n int
	if err := a.base.QueryRow(r.Context(), "SELECT count(*) FROM (SELECT 1 FROM logs LIMIT 1)").Scan(&n); err != nil {
		slog.Error("santé", "erreur", err)
		erreurCode(w, http.StatusServiceUnavailable, "database_unavailable", "database unavailable")
		return
	}
	repondre(w, http.StatusOK, map[string]string{"status": "ok"})
}

// envoyer reçoit le log tel quel dans le corps de la requête. Aucun nom de
// fichier n'est demandé au client : le type se déduit du contenu.
func (a *API) envoyer(w http.ResponseWriter, r *http.Request) {
	jeton := jetonDe(r).ID
	// Per account: associating more devices does not raise the limit.
	if !a.permis(w, &a.limiteEnvois, strconv.FormatInt(*jetonDe(r).Compte, 10)) {
		return
	}
	if err := peutEnvoyer(jetonDe(r)); err != nil {
		a.echec(w, r, err)
		return
	}
	if r.ContentLength > a.config.TailleMax {
		erreurCode(w, http.StatusRequestEntityTooLarge, "log_too_large", "log too large")
		return
	}
	if err := a.checkStorage(); err != nil {
		a.echec(w, r, err)
		return
	}
	tmp, err := os.CreateTemp(filepath.Join(a.base.dossier, "tmp"), "envoi-")
	if err != nil {
		a.interne(w, r, err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	taille, err := io.Copy(io.MultiWriter(tmp, h), http.MaxBytesReader(w, r.Body, a.config.TailleMax))
	if err != nil {
		var trop *http.MaxBytesError
		var disque *os.PathError
		switch {
		case errors.As(err, &trop):
			erreurCode(w, http.StatusRequestEntityTooLarge, "log_too_large", "log too large")
		case errors.As(err, &disque):
			a.interne(w, r, err)
		default:
			erreurCode(w, http.StatusBadRequest, "upload_interrupted", "upload interrupted")
		}
		return
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		a.interne(w, r, err)
		return
	}
	sha := hex.EncodeToString(h.Sum(nil))
	if a.dejaRecu(w, r, sha) {
		return
	}
	extension, err := evtc.Verifier(tmp.Name(), a.config.TailleMaxBrut)
	if errors.Is(err, evtc.ErrInvalide) {
		erreurCode(w, http.StatusUnprocessableEntity, "invalid_log", err.Error())
		return
	} else if err != nil {
		a.interne(w, r, err)
		return
	}
	// The file is moved between the insertion and the commit: a refused log
	// leaves nothing on the disk, and a crash leaves at worst an orphan file,
	// never a recorded log without its file.
	chemin := cheminLog(sha, extension)
	var id int64
	err = pgx.BeginFunc(r.Context(), a.base, func(tx pgx.Tx) error {
		if err := a.lockSender(r.Context(), tx, jetonDe(r)); err != nil {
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
		if err := a.admit(r.Context(), tx, *jetonDe(r).Compte, taille); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `INSERT INTO logs (sha256, path, size_bytes, token_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT (sha256) DO NOTHING RETURNING id`,
			sha, chemin, taille, jeton).Scan(&id); err != nil {
			return err
		}
		if err := a.noterEnvoi(r.Context(), tx, id, jetonDe(r)); err != nil {
			return err
		}
		return a.base.ranger(tmp.Name(), chemin)
	})
	if errors.Is(err, pgx.ErrNoRows) { // même log envoyé deux fois en même temps
		if !a.dejaRecu(w, r, sha) {
			a.interne(w, r, errors.New("log en double introuvable"))
		}
		return
	} else if err != nil {
		a.echec(w, r, err)
		return
	}
	a.file.Reveiller()
	repondre(w, http.StatusAccepted, map[string]any{"id": id, "status": enAttente, "duplicate": false})
}

// dejaRecu répond si ce fichier est connu, après avoir noté ce nouvel envoi :
// le combat peut ainsi appartenir aussi à la guilde de ce joueur.
func (a *API) dejaRecu(w http.ResponseWriter, r *http.Request, sha string) bool {
	var id int64
	var etat string
	err := pgx.BeginFunc(r.Context(), a.base, func(tx pgx.Tx) error {
		if err := a.lockSender(r.Context(), tx, jetonDe(r)); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), "SELECT id, status FROM logs WHERE sha256 = $1", sha).Scan(&id, &etat); err != nil {
			return err
		}
		return a.noterEnvoi(r.Context(), tx, id, jetonDe(r))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	} else if err != nil {
		a.echec(w, r, err)
		return true
	}
	repondre(w, http.StatusOK, map[string]any{"id": id, "status": etat, "duplicate": true})
	return true
}

func (a *API) log(w http.ResponseWriter, r *http.Request) {
	var l struct {
		ID       int64  `json:"id"`
		Etat     string `json:"status"`
		RecuLe   string `json:"received_at"`
		Essais   int    `json:"attempts"`
		Erreur   string `json:"error,omitempty"`
		CombatID *int64 `json:"fight_id"`
	}
	// A device follows only the logs it sent, a site session those of its account.
	// Fights are public, their logs are not.
	j := jetonDe(r)
	var recu time.Time
	err := a.base.QueryRow(r.Context(), `SELECT id, status, received_at, attempts, error, fight_id FROM logs
		WHERE id = $1 AND (token_id = $2 OR $3 AND
			EXISTS (SELECT 1 FROM uploads WHERE log_id = logs.id AND account_id = $4))`,
		identifiant(r), j.ID, j.duSite(), j.Compte).
		Scan(&l.ID, &l.Etat, &recu, &l.Essais, &l.Erreur, &l.CombatID)
	if errors.Is(err, pgx.ErrNoRows) {
		erreurCode(w, http.StatusNotFound, "log_not_found", "unknown log")
		return
	} else if err != nil {
		a.interne(w, r, err)
		return
	}
	l.RecuLe = date(recu)
	repondre(w, http.StatusOK, l)
}

// identifiant rend 0, qui n'existe jamais, si l'adresse n'a pas de nombre.
func identifiant(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func (a *API) combat(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), identifiant(r)
	c, err := a.combatLisible(ctx, id)
	if err == nil {
		c.Joueurs, err = lister(ctx, a.base, func(l ligne) (j Joueur, err error) {
			err = l.Scan(&j.Compte, &j.Personnage, &j.Specialisation, &j.Groupe)
			return j.seenBy(jetonDe(r)), err
		}, "SELECT account_name, character_name, specialization, subgroup FROM players WHERE fight_id = $1 ORDER BY subgroup, id", id)
	}
	if err == nil {
		c.Logs, err = lister(ctx, a.base, func(l ligne) (n int64, err error) {
			err = l.Scan(&n)
			return
		}, "SELECT id FROM logs WHERE fight_id = $1 ORDER BY id", id)
	}
	if err != nil {
		a.echec(w, r, err)
		return
	}
	repondre(w, http.StatusOK, c)
}

func lister[T any](ctx context.Context, b *Base, lire func(ligne) (T, error), requete string, args ...any) ([]T, error) {
	lignes, err := b.Query(ctx, requete, args...)
	if err != nil {
		return nil, err
	}
	defer lignes.Close()
	liste := []T{}
	for lignes.Next() {
		v, err := lire(lignes)
		if err != nil {
			return nil, err
		}
		liste = append(liste, v)
	}
	return liste, lignes.Err()
}

// combats liste les combats, du plus récent au plus ancien.
func (a *API) combats(w http.ResponseWriter, r *http.Request) {
	condition, args, page, parPage, err := filtres(r.URL.Query())
	if err != nil {
		erreurCode(w, http.StatusBadRequest, "invalid_parameter", err.Error())
		return
	}
	var total int
	if err := a.base.QueryRow(r.Context(), "SELECT count(*) FROM fights WHERE "+condition, args...).Scan(&total); err != nil {
		a.interne(w, r, err)
		return
	}
	liste, err := lister(r.Context(), a.base, lireCombat,
		"SELECT "+colonnesCombat+" FROM fights WHERE "+condition+fmt.Sprintf(" ORDER BY started_at DESC, id DESC LIMIT %d OFFSET %d", parPage, (page-1)*parPage), args...)
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"total": total, "page": page, "per_page": parPage, "fights": liste})
}

func filtres(q url.Values) (condition string, args []any, page, parPage int, err error) {
	conditions := []string{"true"}
	ajouter := func(condition string, v any) {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf(condition, len(args)))
	}
	nombre := func(nom string, defaut, max int) int {
		if !q.Has(nom) {
			return defaut
		}
		n, e := strconv.Atoi(q.Get(nom))
		if e != nil || n < 1 || n > max {
			err = errors.New("invalid parameter " + nom)
		}
		return n
	}
	page, parPage = nombre("page", 1, 1_000_000), nombre("per_page", 25, 100)
	// boss est répétable : une fiche de guide peut avoir plusieurs identifiants.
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
		ajouter("boss_id = ANY($%d)", ids)
	}
	if v := q.Get("result"); v != "" {
		if v != "down" && v != "try" {
			err = errors.New("invalid parameter result: down or try expected")
		}
		ajouter("result = $%d", v)
	}
	// "from" is inclusive, "to" is exclusive.
	for nom, operateur := range map[string]string{"from": ">=", "to": "<"} {
		if v := q.Get(nom); v != "" {
			t, e := time.Parse(time.RFC3339, v)
			if e != nil {
				t, e = time.Parse(time.DateOnly, v)
			}
			if e != nil {
				err = errors.New("invalid parameter " + nom + ": YYYY-MM-DD or RFC 3339 date expected")
			}
			ajouter("started_at "+operateur+" $%d", t)
		}
	}
	return strings.Join(conditions, " AND "), args, page, parPage, err
}
