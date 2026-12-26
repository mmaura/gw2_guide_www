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
	http.Handler
}

func nouvelleAPI(b *Base, c Config, f *Convertisseur) *API {
	a := &API{base: b, config: c, file: f, gw2: nouveauClientGW2(c.APIGW2),
		preuves: nouvellesPreuves(), facteur: nouveauFacteur(c.SMTP)}
	a.limiteEnvois.nombre = c.EnvoisParMin
	a.limiteIP.nombre = c.DemandesParIP
	// L'API officielle admet 300 demandes par minute et par IP ; une connexion en fait deux.
	a.limiteGW2.nombre = 100
	a.limiteConnexions.nombre = 10 // par adresse mail ou par compte
	a.limiteCourriels.nombre, a.limiteCourriels.periode = 3, 15*time.Minute
	// Un compte ne sert pas à écrire à beaucoup d'adresses.
	a.limiteCourrielsCompte.nombre, a.limiteCourrielsCompte.periode = 5, time.Hour
	m := http.NewServeMux()
	m.HandleFunc("GET /api/sante", a.sante)
	m.HandleFunc("POST /api/logs", a.protege(envoi, a.envoyer))
	m.HandleFunc("GET /api/logs/{id}", a.protege(suivi, a.log))
	m.HandleFunc("GET /api/combats", a.protege(lecture, a.combats))
	m.HandleFunc("GET /api/combats/{id}", a.protege(lecture, a.combat))
	m.HandleFunc("POST /api/defis", a.limite(a.defi))
	m.HandleFunc("POST /api/connexions", a.limite(a.connexion))
	m.HandleFunc("GET /api/jetons", a.protege(session, a.jetons))
	m.HandleFunc("DELETE /api/jetons/{id}", a.protege(session, a.revoquer))
	m.HandleFunc("POST /api/associations", a.protege(gestion, a.limite(a.associer)))
	m.HandleFunc("POST /api/associations/apercu", a.limite(a.apercu))
	m.HandleFunc("POST /api/associations/echange", a.limite(a.echanger))
	m.HandleFunc("POST /api/appartenance", a.protege(gestion, a.limite(a.appartenance)))
	m.HandleFunc("GET /api/compte", a.protege(session, a.profil))
	m.HandleFunc("POST /api/courriels", a.protege(session, a.limite(a.demanderCompte)))
	m.HandleFunc("POST /api/courriels/apercu", a.limite(a.apercuLien))
	m.HandleFunc("POST /api/courriels/confirmer", a.limite(a.confirmer))
	m.HandleFunc("POST /api/sessions", a.limite(a.entrer))
	m.HandleFunc("POST /api/oublis", a.limite(a.oublier))
	m.HandleFunc("PUT /api/mot-de-passe", a.protege(gestion, a.limite(a.changerMotDePasse)))
	m.HandleFunc("GET /api/coffre", a.protege(gestion, a.lireCoffre))
	m.HandleFunc("PUT /api/coffre", a.protege(gestion, a.ecrireCoffre))
	m.HandleFunc("DELETE /api/coffre", a.protege(gestion, a.effacerCoffre))
	m.HandleFunc("POST /api/compte/suppression", a.protege(gestion, a.limite(a.supprimer)))
	m.HandleFunc("GET /api/classements", a.protege(gestion, a.classements))
	m.HandleFunc("POST /api/classements", a.protege(gestion, a.classer))
	a.Handler = a.commun(m)
	return a
}

func repondre(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func erreur(w http.ResponseWriter, code int, message string) {
	repondre(w, code, map[string]string{"erreur": message})
}

// erreurCode ajoute un code fixe, pour que le site choisisse son message.
func erreurCode(w http.ResponseWriter, code int, nom, message string) {
	repondre(w, code, map[string]string{"erreur": message, "code": nom})
}

func (a *API) interne(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil {
		slog.Error("requête", "chemin", r.URL.Path, "erreur", err)
	}
	erreur(w, http.StatusInternalServerError, "erreur interne")
}

// refus est une erreur à dire telle quelle au client.
type refus struct {
	statut       int
	nom, message string
}

func (e refus) Error() string { return e.message }

var errJeton = refus{http.StatusUnauthorized, "jeton", "jeton absent, inconnu, expiré ou révoqué"}

// echec répond à une erreur : refus prévu, ou erreur interne à journaliser.
func (a *API) echec(w http.ResponseWriter, r *http.Request, err error) {
	var e refus
	if !errors.As(err, &e) {
		a.interne(w, r, err)
		return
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
		if r.URL.Path != "/api/sante" {
			slog.Info("requête", "methode", r.Method, "chemin", r.URL.Path, "code", rep.code,
				"duree_ms", time.Since(debut).Milliseconds())
		}
	})
}

type cleJeton struct{}

func jetonDe(r *http.Request) Jeton { return r.Context().Value(cleJeton{}).(Jeton) }

func (a *API) protege(acces string, suite http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		type_, clair, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		var j Jeton
		valide := false
		if strings.EqualFold(type_, "Bearer") && clair != "" {
			var err error
			if j, valide, err = a.base.verifierJeton(r.Context(), clair); err != nil {
				a.interne(w, r, err)
				return
			}
		}
		if !valide {
			a.echec(w, r, errJeton)
			return
		}
		if !j.permet(acces) {
			erreurCode(w, http.StatusForbidden, "portee", "ce jeton ne permet pas cette action")
			return
		}
		suite(w, r.WithContext(context.WithValue(r.Context(), cleJeton{}, j)))
	}
}

func (a *API) sante(w http.ResponseWriter, r *http.Request) {
	var n int
	if err := a.base.QueryRow(r.Context(), "SELECT count(*) FROM (SELECT 1 FROM logs LIMIT 1)").Scan(&n); err != nil {
		slog.Error("santé", "erreur", err)
		erreur(w, http.StatusServiceUnavailable, "base indisponible")
		return
	}
	repondre(w, http.StatusOK, map[string]string{"etat": "ok"})
}

// envoyer reçoit le log tel quel dans le corps de la requête. Aucun nom de
// fichier n'est demandé au client : le type se déduit du contenu.
func (a *API) envoyer(w http.ResponseWriter, r *http.Request) {
	jeton := jetonDe(r).ID
	if !a.permis(w, &a.limiteEnvois, strconv.FormatInt(jeton, 10)) {
		return
	}
	if err := a.peutEnvoyer(r.Context(), jetonDe(r)); err != nil {
		a.echec(w, r, err)
		return
	}
	if r.ContentLength > a.config.TailleMax {
		erreur(w, http.StatusRequestEntityTooLarge, "log trop gros")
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
			erreur(w, http.StatusRequestEntityTooLarge, "log trop gros")
		case errors.As(err, &disque):
			a.interne(w, r, err)
		default:
			erreur(w, http.StatusBadRequest, "envoi interrompu")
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
		erreur(w, http.StatusUnprocessableEntity, err.Error())
		return
	} else if err != nil {
		a.interne(w, r, err)
		return
	}
	// Fichier d'abord, base ensuite : une coupure laisse au pire un fichier
	// orphelin, jamais un log enregistré sans fichier.
	chemin := cheminLog(sha, extension)
	if err := a.base.ranger(tmp.Name(), chemin); err != nil {
		a.interne(w, r, err)
		return
	}
	var id int64
	err = pgx.BeginFunc(r.Context(), a.base, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `INSERT INTO logs (sha256, chemin, taille, jeton_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT (sha256) DO NOTHING RETURNING id`,
			sha, chemin, taille, jeton).Scan(&id); err != nil {
			return err
		}
		return a.noterEnvoi(r.Context(), tx, id, jetonDe(r))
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
	repondre(w, http.StatusAccepted, map[string]any{"id": id, "etat": enAttente, "doublon": false})
}

// dejaRecu répond si ce fichier est connu, après avoir noté ce nouvel envoi :
// le combat peut ainsi appartenir aussi à la guilde de ce joueur.
func (a *API) dejaRecu(w http.ResponseWriter, r *http.Request, sha string) bool {
	var id int64
	var etat string
	err := pgx.BeginFunc(r.Context(), a.base, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), "SELECT id, etat FROM logs WHERE sha256 = $1", sha).Scan(&id, &etat); err != nil {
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
	repondre(w, http.StatusOK, map[string]any{"id": id, "etat": etat, "doublon": true})
	return true
}

func (a *API) log(w http.ResponseWriter, r *http.Request) {
	var l struct {
		ID       int64  `json:"id"`
		Etat     string `json:"etat"`
		RecuLe   string `json:"recu_le"`
		Essais   int    `json:"essais"`
		Erreur   string `json:"erreur,omitempty"`
		CombatID *int64 `json:"combat_id"`
	}
	// Un appareil ne suit que les logs qu'il a envoyés. Une session du site voit
	// ceux de son compte et ceux des combats qu'elle peut lire.
	j := jetonDe(r)
	guildes, err := a.guildesLisibles(r.Context(), j)
	if err != nil && !errors.As(err, new(refus)) {
		a.interne(w, r, err)
		return
	}
	var recu time.Time
	err = a.base.QueryRow(r.Context(), `SELECT id, etat, recu_le, essais, erreur, combat_id FROM logs
		WHERE id = $1 AND ($2 OR jeton_id = $3 OR $4 AND (
			EXISTS (SELECT 1 FROM envois WHERE log_id = logs.id AND compte_id = $5)
			OR EXISTS (SELECT 1 FROM combats WHERE combats.id = logs.combat_id AND `+combatVisible(6)+`)))`,
		identifiant(r), j.Compte == nil, j.ID, j.duSite(), j.Compte, guildes).
		Scan(&l.ID, &l.Etat, &recu, &l.Essais, &l.Erreur, &l.CombatID)
	if errors.Is(err, pgx.ErrNoRows) {
		erreur(w, http.StatusNotFound, "log inconnu")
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
	j := jetonDe(r)
	guildes, err := a.guildesLisibles(ctx, j)
	if err != nil {
		a.echec(w, r, err)
		return
	}
	// Un combat interdit répond comme un combat inconnu.
	c, err := lireCombat(a.base.QueryRow(ctx, "SELECT "+colonnesCombat+" FROM combats WHERE id = $1 AND ($2 OR "+combatVisible(3)+")",
		id, j.Compte == nil, guildes))
	if errors.Is(err, pgx.ErrNoRows) {
		erreur(w, http.StatusNotFound, "combat inconnu")
		return
	}
	if err == nil {
		c.Joueurs, err = lister(ctx, a.base, func(l ligne) (j Joueur, err error) {
			err = l.Scan(&j.Compte, &j.Personnage, &j.Specialisation, &j.Groupe)
			return
		}, "SELECT compte, personnage, specialisation, groupe FROM joueurs WHERE combat_id = $1 ORDER BY groupe, id", id)
	}
	if err == nil {
		c.Logs, err = lister(ctx, a.base, func(l ligne) (n int64, err error) {
			err = l.Scan(&n)
			return
		}, "SELECT id FROM logs WHERE combat_id = $1 ORDER BY id", id)
	}
	if err != nil {
		a.interne(w, r, err)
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
		erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	if j := jetonDe(r); j.Compte != nil {
		guildes, err := a.guildesLisibles(r.Context(), j)
		if err != nil {
			a.echec(w, r, err)
			return
		}
		args = append(args, guildes)
		condition += " AND " + combatVisible(len(args))
	}
	var total int
	if err := a.base.QueryRow(r.Context(), "SELECT count(*) FROM combats WHERE "+condition, args...).Scan(&total); err != nil {
		a.interne(w, r, err)
		return
	}
	liste, err := lister(r.Context(), a.base, lireCombat,
		"SELECT "+colonnesCombat+" FROM combats WHERE "+condition+fmt.Sprintf(" ORDER BY debut DESC, id DESC LIMIT %d OFFSET %d", parPage, (page-1)*parPage), args...)
	if err != nil {
		a.interne(w, r, err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"total": total, "page": page, "par_page": parPage, "combats": liste})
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
			err = errors.New("paramètre " + nom + " invalide")
		}
		return n
	}
	page, parPage = nombre("page", 1, 1_000_000), nombre("par_page", 25, 100)
	// boss est répétable : une fiche de guide peut avoir plusieurs identifiants.
	if boss := q["boss"]; len(boss) > 20 {
		err = errors.New("trop de boss")
	} else if len(boss) > 0 {
		ids := make([]int32, len(boss))
		for i, v := range boss {
			n, e := strconv.ParseInt(v, 10, 32)
			if e != nil {
				err = errors.New("paramètre boss invalide")
			}
			ids[i] = int32(n)
		}
		ajouter("boss_id = ANY($%d)", ids)
	}
	if v := q.Get("resultat"); v != "" {
		if v != "down" && v != "try" {
			err = errors.New("paramètre resultat invalide : down ou try")
		}
		ajouter("resultat = $%d", v)
	}
	// du est inclus, au est exclu.
	for nom, operateur := range map[string]string{"du": ">=", "au": "<"} {
		if v := q.Get(nom); v != "" {
			t, e := time.Parse(time.RFC3339, v)
			if e != nil {
				t, e = time.Parse(time.DateOnly, v)
			}
			if e != nil {
				err = errors.New("paramètre " + nom + " invalide : AAAA-MM-JJ ou date RFC 3339")
			}
			ajouter("debut "+operateur+" $%d", t)
		}
	}
	return strings.Join(conditions, " AND "), args, page, parPage, err
}
