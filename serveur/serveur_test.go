package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// fauxEI imite la ligne de commande d'Elite Insights : un faux log contient,
// après « EVTC », le JSON à rendre ou un mot qui choisit la panne.
const fauxEI = `
[ -z "$SMTP_PASSWORD" ] || exit 1 # nos réglages ne doivent pas lui parvenir
sortie=$(sed -n 's/^OutLocation=//p' "$2")
grep -q '^UploadToDPSReports=false' "$2" && grep -q '^UploadToWingman=false' "$2" || exit 1
corps=$(tail -c +5 "$3")
case "$corps" in
REFUS*) echo 'Processed - {"parsed":false,"reason":"FileContent"}' ;;
PANNE*) echo 'Processed - {"parsed":false,"reason":"Fatal"}' ;;
MUET*) echo rien ;;
LENT*) sleep 60 & wait ;;
*) printf %s "$corps" > "$sortie/log.json"; echo 'Processed - {"parsed":true}' ;;
esac
`

// parallelPool is the pool of the tests that send simultaneous requests.
const parallelPool = 4

// withPool sets the size of the connection pool, whatever the machine.
func withPool(address string, size int) string {
	u, _ := url.Parse(address)
	q := u.Query()
	q.Set("pool_max_conns", fmt.Sprint(size))
	u.RawQuery = q.Encode()
	return u.String()
}

// baseVide crée une base jetable sur le PostgreSQL de test (local.sh tester).
func baseVide(t *testing.T) string {
	t.Helper()
	adresse := os.Getenv("TEST_DATABASE_URL")
	if adresse == "" {
		t.Fatal("TEST_DATABASE_URL manque : lancer « sh serveur/local.sh tester »")
	}
	ctx := context.Background()
	c, err := pgx.Connect(ctx, adresse)
	if err != nil {
		t.Fatal(err)
	}
	nom := "essai_" + strings.ToLower(rand.Text())
	if _, err := c.Exec(ctx, "CREATE DATABASE "+nom); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Exec(ctx, "DROP DATABASE "+nom+" WITH (FORCE)")
		c.Close(ctx)
	})
	u, _ := url.Parse(adresse)
	u.Path = nom
	return u.String()
}

type banc struct {
	*testing.T
	config  Config
	base    *Database
	file    *Converter
	api     http.Handler
	account int64  // verified, member of « guilde » only
	jeton   string // its site session
}

// interne donne accès aux réglages de l'API sous test.
func (b *banc) interne() *API { return b.api.(*API) }

// monter prepares a server whose pool has a single connection: code that asks for
// a second one while holding the first blocks at once, on any machine, instead of
// only under load on a small one. Tests of simultaneous requests use parallelPool.
func monter(t *testing.T, regler func(*Config)) *banc {
	t.Helper()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	dossier := t.TempDir()
	script := filepath.Join(dossier, "ei.sh")
	os.WriteFile(script, []byte(fauxEI), 0o600)
	c := Config{
		DataDir: filepath.Join(dossier, "donnees"), EICommand: []string{"sh", script},
		Origins: []string{"https://permis.example"}, EITimeout: 10 * time.Second, MaxAttempts: 2,
		MaxSize: 1 << 20, MaxRawSize: 1 << 20, UploadsPerMin: 100, Tolerance: 10 * time.Second,
		Lease: time.Minute, DatabaseURL: withPool(baseVide(t), 1), SiteDuration: time.Hour, DeviceDuration: 48 * time.Hour, RequestsPerIP: 1000,
		UploadQuotaCount: 1000, UploadQuotaSize: 1 << 30, UploadQuotaPeriod: 24 * time.Hour, MaxDevices: 100,
		QueueMaxPerAccount: 1000, QueueMaxTotal: 1000, MinFreeSpace: 1,
		AccountHashSecret: []byte(strings.Repeat("test-secret-", 3)),
	}
	if regler != nil {
		regler(&c)
	}
	b, err := openDatabase(context.Background(), c.DatabaseURL, c.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	var account int64
	if err := b.QueryRow(context.Background(), `WITH c AS (
			INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash)
			VALUES ('BENCH', 'Bench.0000', now(), 'bench@exemple.test', 'x') RETURNING id)
		INSERT INTO account_guilds (account_id, guild_id) SELECT id, $1 FROM c RETURNING account_id`, guilde).Scan(&account); err != nil {
		t.Fatal(err)
	}
	_, jeton, err := createToken(context.Background(), b, "password", &account, "Bench", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	f := newConverter(b, c)
	return &banc{t, c, b, f, newAPI(b, c, f), account, jeton}
}

func (b *banc) appel(methode, chemin, jeton string, corps []byte) (int, map[string]any) {
	b.Helper()
	// A request waiting for a connection that never comes must fail quickly.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := httptest.NewRequest(methode, chemin, bytes.NewReader(corps)).WithContext(ctx)
	if jeton != "" {
		r.Header.Set("Authorization", "Bearer "+jeton)
	}
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	if ctx.Err() != nil {
		b.Fatalf("%s %s: no answer in time, second connection requested inside a transaction?", methode, chemin)
	}
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		b.Fatalf("%s %s : réponse non JSON %q", methode, chemin, w.Body)
	}
	b.checkError(methode+" "+chemin, w.Code, v)
	return w.Code, v
}

func (b *banc) attendu(quoi string, obtenu, voulu any) {
	b.Helper()
	if fmt.Sprint(obtenu) != fmt.Sprint(voulu) {
		b.Errorf("%s : obtenu %v, voulu %v", quoi, obtenu, voulu)
	}
}

func (b *banc) envoyer(contenu string) string {
	b.Helper()
	code, v := b.appel("POST", "/api/logs", b.jeton, []byte("EVTC"+contenu))
	b.attendu("code d'envoi", code, 202)
	return fmt.Sprint(v["id"])
}

// vider converts every waiting log, in order of arrival whatever the account:
// the number of a fight then tells its log. TestQueueTurns covers the turns.
func (b *banc) vider() {
	b.Helper()
	for {
		b.sql("DELETE FROM conversion_turns")
		t, err := b.file.prendre(context.Background())
		if err != nil {
			return
		}
		b.file.traiter(context.Background(), t)
	}
}

func (b *banc) etat(id string) map[string]any {
	b.Helper()
	_, v := b.appel("GET", "/api/logs/"+id, b.jeton, nil)
	return v
}

// combatEI fabrique un JSON d'Elite Insights à deux cibles principales.
// Un compte écrit « nom@guilde » porte cette guilde.
func combatEI(boss int, succes bool, debut string, duree int, comptes ...string) string {
	joueurs := []map[string]any{{"account": "PNJ", "friendlyNPC": true}}
	for _, c := range comptes {
		c, g, porte := strings.Cut(c, "@")
		j := map[string]any{"account": c, "name": "P " + c, "profession": "Herald", "group": 1}
		if porte {
			j["guildID"] = g
		}
		joueurs = append(joueurs, j)
	}
	j, _ := json.Marshal(map[string]any{
		"eliteInsightsVersion": "0", "triggerID": boss, "fightName": "Boss", "success": succes,
		"isCM": true, "fractalScale": 97, "durationMS": duree, "timeStartStd": debut, "instanceIP": "192.0.2.1",
		"targets": []map[string]any{
			{"id": 1, "name": "A", "healthPercentBurned": 100}, {"id": 2, "name": "B", "healthPercentBurned": 40.5},
			{"id": 3, "name": "Sbire", "healthPercentBurned": 0}},
		"players": joueurs,
		"phases":  []map[string]any{{"targetPriorities": map[string]string{"0": "MAIN", "1": "MAIN", "2": "BLOCKING"}}},
	})
	return string(j)
}

func TestParcoursComplet(t *testing.T) {
	t.Setenv("SMTP_PASSWORD", "secret")
	b := monter(t, nil)
	contenu := combatEI(7, false, "2026-01-02 21:00:00 +01:00", 5000, "a.1", "b.2")
	id := b.envoyer(contenu)
	b.attendu("état avant", b.etat(id)["status"], statusPending)
	b.vider()
	b.attendu("état après", b.etat(id)["status"], statusDone)

	code, c := b.appel("GET", "/api/fights/1", b.jeton, nil)
	b.attendu("code", code, 200)
	b.attendu("résultat", c["result"], "try")
	b.attendu("date UTC", c["started_at"], "2026-01-02T20:00:00Z")
	b.attendu("vie restante, moyenne des 2 cibles principales", c["health_left"], 29.75)
	b.attendu("cibles", len(c["targets"].([]any)), 2)
	b.attendu("joueurs sans PNJ", len(c["players"].([]any)), 2)
	b.attendu("cm", c["cm"], true)

	code, v := b.appel("POST", "/api/logs", b.jeton, []byte("EVTC"+contenu))
	b.attendu("doublon exact", fmt.Sprint(code, v["id"], v["duplicate"]), "200 1 true")

	// L'adresse de l'instance n'est pas dans le JSON gardé.
	filepath.Walk(b.base.folder, func(p string, i os.FileInfo, _ error) error {
		if i.IsDir() || strings.HasSuffix(p, ".evtc") {
			return nil
		}
		octets, _ := os.ReadFile(p)
		if strings.HasSuffix(p, ".gz") {
			z, err := gzip.NewReader(bytes.NewReader(octets))
			if err != nil {
				t.Fatal(err)
			}
			octets, _ = io.ReadAll(z)
			if !bytes.Contains(octets, []byte("triggerID")) {
				t.Error("JSON gardé incomplet")
			}
		}
		if bytes.Contains(octets, []byte("192.0.2.1")) || bytes.Contains(octets, []byte(b.jeton)) {
			t.Errorf("donnée sensible dans %s", filepath.Base(p))
		}
		return nil
	})
	restes, _ := os.ReadDir(filepath.Join(b.base.folder, "tmp"))
	b.attendu("fichiers temporaires", len(restes), 0)
}

func TestMemeCombat(t *testing.T) {
	b := monter(t, nil)
	b.envoyer(combatEI(7, false, "2026-01-02 20:00:00 +00:00", 4000, "a.1", "b.2")) // parti avant la fin
	b.envoyer(combatEI(7, true, "2026-01-02 20:00:03 +00:00", 9000, "b.2", "a.1"))  // même combat
	b.envoyer(combatEI(7, false, "2026-01-02 20:00:04 +00:00", 9500, "a.1", "b.2")) // ne dégrade pas le down
	b.envoyer(combatEI(7, true, "2026-01-02 20:01:00 +00:00", 9000, "a.1", "b.2"))  // trop tard
	b.envoyer(combatEI(7, true, "2026-01-02 20:00:03 +00:00", 9000, "a.1", "c.3"))  // autre groupe
	b.envoyer(combatEI(8, true, "2026-01-02 20:00:03 +00:00", 9000, "a.1", "b.2"))  // autre boss
	b.vider()
	_, v := b.appel("GET", "/api/fights", b.jeton, nil)
	b.attendu("combats", v["total"], 4)
	_, c := b.appel("GET", "/api/fights/1", b.jeton, nil)
	b.attendu("combat réuni", fmt.Sprint(c["result"], c["duration_ms"], c["health_left"], c["logs"], len(c["players"].([]any))), "down9000 0 [1 2 3] 2")
}

func TestFiltres(t *testing.T) {
	b := monter(t, nil)
	for i, boss := range []int{7, 7, 8} {
		b.envoyer(combatEI(boss, i == 0, fmt.Sprintf("2026-01-0%d 20:00:00 +00:00", i+1), 1000, "a.1"))
	}
	b.vider()
	for _, cas := range []struct {
		q           string
		code, total int
		premier     string
	}{
		{"", 200, 3, "3"}, {"?boss=7", 200, 2, "2"}, {"?boss=7&boss=8", 200, 3, "3"},
		{"?result=down", 200, 1, "1"}, {"?from=2026-01-02", 200, 2, "3"},
		{"?from=2026-01-02&to=2026-01-03", 200, 1, "2"}, {"?boss=7&result=try&to=2026-01-02T20:00:01Z", 200, 1, "2"},
		{"?per_page=1&page=2", 200, 3, "2"}, {"?page=9", 200, 3, ""},
		{"?boss=x", 400, 0, ""}, {"?result=x", 400, 0, ""}, {"?from=hier", 400, 0, ""}, {"?per_page=1000", 400, 0, ""},
	} {
		code, v := b.appel("GET", "/api/fights"+cas.q, b.jeton, nil)
		b.attendu(cas.q+" code", code, cas.code)
		if code != 200 {
			continue
		}
		b.attendu(cas.q+" total", v["total"], cas.total)
		premier := ""
		if l := v["fights"].([]any); len(l) > 0 {
			premier = fmt.Sprint(l[0].(map[string]any)["id"])
		}
		b.attendu(cas.q+" premier", premier, cas.premier)
	}
}

func TestJetons(t *testing.T) {
	b := monter(t, nil)
	for _, route := range []string{"POST /api/logs", "GET /api/logs/1", "GET /api/account"} {
		m, c, _ := strings.Cut(route, " ")
		for _, j := range []string{"", "faux"} {
			code, _ := b.appel(m, c, j, nil)
			b.attendu(route+" sans jeton valide", code, 401)
		}
	}
	code, _ := b.appel("GET", "/api/account?token="+b.jeton, "", nil)
	b.attendu("jeton dans l'adresse", code, 401)
	code, _ = b.appel("GET", "/api/health", "", nil)
	b.attendu("santé", code, 200)
	code, _ = b.appel("GET", "/api/account", b.jeton, nil)
	b.attendu("jeton valide", code, 200)
	if err := b.base.revokeToken(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	code, _ = b.appel("GET", "/api/account", b.jeton, nil)
	b.attendu("jeton révoqué", code, 401)
}

func archive(t *testing.T, contenus ...string) []byte {
	t.Helper()
	var s bytes.Buffer
	z := zip.NewWriter(&s)
	for i, c := range contenus {
		w, _ := z.Create(fmt.Sprintf("../../%d", i)) // nom hostile, jamais utilisé
		io.WriteString(w, c)
	}
	z.Close()
	return s.Bytes()
}

func TestEnvoisRefuses(t *testing.T) {
	b := monter(t, nil)
	bonne := archive(t, "EVTC"+strings.Repeat("x", 5000))
	bombe := archive(t, "EVTC"+strings.Repeat("\x00", 2<<20))
	if len(bombe) > 1<<20 {
		t.Fatal("la bombe doit passer la limite d'envoi")
	}
	for _, cas := range []struct {
		nom   string
		corps []byte
		code  int
	}{
		{"vide", nil, 422}, {"texte", []byte("bonjour"), 422}, {"bombe zip", bombe, 422},
		{"archive coupée", bonne[:len(bonne)/2], 422}, {"deux fichiers", archive(t, "EVTC1", "EVTC2"), 422},
		{"autre contenu", archive(t, "MZ....."), 422}, {"trop gros", make([]byte, 1<<20+1), 413}, {"bonne archive", bonne, 202},
	} {
		code, _ := b.appel("POST", "/api/logs", b.jeton, cas.corps)
		b.attendu(cas.nom, code, cas.code)
	}
	// Sans Content-Length, la limite s'applique pendant la lecture.
	r := httptest.NewRequest("POST", "/api/logs", io.MultiReader(bytes.NewReader(make([]byte, 1<<20+1))))
	r.ContentLength = -1
	r.Header.Set("Authorization", "Bearer "+b.jeton)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	b.attendu("trop gros, taille cachée", w.Code, 413)
	var n int
	b.base.QueryRow(context.Background(), "SELECT count(*) FROM logs").Scan(&n)
	b.attendu("logs enregistrés", n, 1)
}

func TestLimiteDeDebit(t *testing.T) {
	b := monter(t, func(c *Config) { c.UploadsPerMin = 2 })
	b.envoyer("1")
	b.envoyer("2")
	code, _ := b.appel("POST", "/api/logs", b.jeton, []byte("EVTC3"))
	b.attendu("3e envoi", code, 429)
	_, autre, _ := createToken(context.Background(), b.base, "device", &b.account, "Autre", time.Hour)
	code, _ = b.appel("POST", "/api/logs", autre, []byte("EVTC3"))
	b.attendu("other device of the same account", code, 429)
	var other int64
	b.base.QueryRow(context.Background(), `INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash)
		VALUES ('OTHER', 'Other.0000', now(), 'other@exemple.test', 'x') RETURNING id`).Scan(&other)
	_, autre, _ = createToken(context.Background(), b.base, "device", &other, "Autre", time.Hour)
	code, _ = b.appel("POST", "/api/logs", autre, []byte("EVTC3"))
	b.attendu("other account", code, 202)
	l := rateLimiter{number: 60}
	t0 := time.Now()
	for range 60 {
		l.take("1", t0)
	}
	b.attendu("réserve vide", l.take("1", t0) > 0, true)
	b.attendu("réserve après 2 s", l.take("1", t0.Add(2*time.Second)), time.Duration(0))
}

func TestEchecsEtEssais(t *testing.T) {
	b := monter(t, func(c *Config) { c.EITimeout = 300 * time.Millisecond })
	refus, panne, muet, lent, faux := b.envoyer("REFUS"), b.envoyer("PANNE"), b.envoyer("MUET"), b.envoyer("LENT"), b.envoyer("{}")
	debut := time.Now()
	b.vider()
	if d := time.Since(debut); d > 8*time.Second {
		t.Errorf("le délai maximal n'est pas respecté : %s", d)
	}
	for id, essais := range map[string]int{refus: 1, panne: 2, muet: 2, lent: 2, faux: 1} {
		e := b.etat(id)
		b.attendu("log "+id, fmt.Sprint(e["status"], e["attempts"]), fmt.Sprint(statusFailed, essais))
	}
}

func (b *banc) sql(requete string, args ...any) {
	b.Helper()
	if _, err := b.base.Exec(context.Background(), requete, args...); err != nil {
		b.Fatal(err)
	}
}

func TestReprise(t *testing.T) {
	b := monter(t, nil)
	ctx := context.Background()
	id := b.envoyer(combatEI(7, true, "2026-01-02 20:00:00 +00:00", 1, "a.1"))
	perdu, err := b.file.prendre(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.attendu("pris", b.etat(id)["status"], statusProcessing)
	b.vider()
	b.attendu("bail en cours : log laissé", b.etat(id)["status"], statusProcessing)
	b.sql("UPDATE logs SET lease_expires_at = now() - interval '1 second'")
	repris, err := b.file.prendre(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.file.traiter(ctx, perdu) // l'ancien exemplaire se réveille : il ne touche à rien
	b.attendu("bail perdu", fmt.Sprint(b.etat(id)["status"], b.etat(id)["attempts"], b.etat(id)["fight_id"]), "processing2 <nil>")
	b.file.traiter(ctx, repris)
	b.attendu("repris", fmt.Sprint(b.etat(id)["status"], b.etat(id)["attempts"]), "done2")

	// Un log interrompu à chaque essai n'est pas repris sans fin.
	id = b.envoyer("PANNE")
	b.sql("UPDATE logs SET status = $1, attempts = 2, lease = 'x', lease_expires_at = now() - interval '1 second' WHERE status = $2", statusProcessing, statusPending)
	b.vider()
	b.attendu("écarté", b.etat(id)["status"], statusFailed)

	// Un arrêt propre pendant une conversion ne coûte pas d'essai.
	id = b.envoyer("LENT")
	ctx, annuler := context.WithCancel(ctx)
	time.AfterFunc(500*time.Millisecond, annuler)
	b.file.Run(ctx)
	b.attendu("arrêt propre", fmt.Sprint(b.etat(id)["status"], b.etat(id)["attempts"]), "pending0")
}

// Une conversion plus longue que le bail le garde ; un bail volé l'arrête.
func TestBailRenouvele(t *testing.T) {
	b := monter(t, func(c *Config) {
		c.Lease = 600 * time.Millisecond
		c.EITimeout = 1500 * time.Millisecond
		c.MaxAttempts = 1
	})
	id := b.envoyer("LENT")
	p, _ := b.file.prendre(context.Background())
	fini := make(chan struct{})
	go func() { b.file.traiter(context.Background(), p); close(fini) }()
	time.Sleep(time.Second)
	if _, err := b.file.prendre(context.Background()); err == nil {
		t.Error("log pris pendant sa conversion")
	}
	<-fini
	b.attendu("délai dépassé", b.etat(id)["status"], statusFailed)

	b.sql("UPDATE logs SET status = $1, attempts = 0", statusPending)
	p, _ = b.file.prendre(context.Background())
	time.AfterFunc(300*time.Millisecond, func() { b.sql("UPDATE logs SET lease = 'autre', lease_expires_at = now() + interval '1 hour'") })
	debut := time.Now()
	b.file.traiter(context.Background(), p)
	if d := time.Since(debut); d > 1200*time.Millisecond {
		t.Errorf("conversion non interrompue après la perte du bail : %s", d)
	}
	b.attendu("bail volé", b.etat(id)["status"], statusProcessing)
}

// Deux exemplaires du serveur, même base et même dossier.
func TestDeuxExemplaires(t *testing.T) {
	b := monter(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	autre, err := openDatabase(context.Background(), b.config.DatabaseURL, b.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer autre.Close()
	f2 := newConverter(autre, b.config)
	api2 := newAPI(autre, b.config, f2)

	// 10 combats, chacun vu par 4 joueurs, chaque log envoyé 2 fois à la fois.
	var g sync.WaitGroup
	var acceptes, doublons atomic.Int32
	for combat := range 10 {
		for joueur := range 4 {
			corps := "EVTC" + combatEI(7, joueur == 3, fmt.Sprintf("2026-01-02 20:%02d:0%d +00:00", combat, joueur), 1000+joueur, "a.1", "b.2")
			for _, api := range []http.Handler{b.api, api2} {
				g.Go(func() {
					r := httptest.NewRequest("POST", "/api/logs", strings.NewReader(corps))
					r.Header.Set("Authorization", "Bearer "+b.jeton)
					w := httptest.NewRecorder()
					api.ServeHTTP(w, r)
					switch w.Code {
					case 202:
						acceptes.Add(1)
					case 200:
						doublons.Add(1)
					default:
						t.Errorf("envoi : %d %s", w.Code, w.Body)
					}
				})
			}
		}
	}
	g.Wait()
	b.attendu("envois acceptés et doublons", fmt.Sprint(acceptes.Load(), doublons.Load()), "40 40")

	var pris sync.Map
	for _, f := range []*Converter{b.file, b.file, f2, f2} {
		g.Go(func() {
			for {
				p, err := f.prendre(context.Background())
				if err != nil {
					return
				}
				if _, deja := pris.LoadOrStore(p.id, true); deja {
					t.Errorf("log %d pris deux fois", p.id)
				}
				f.traiter(context.Background(), p)
			}
		})
	}
	g.Wait()
	_, v := b.appel("GET", "/api/fights?result=down", b.jeton, nil)
	b.attendu("combats réunis", v["total"], 10)
	_, v = b.appel("GET", "/api/fights", b.jeton, nil)
	b.attendu("aucun combat en double", v["total"], 10)
	for _, c := range v["fights"].([]any) {
		b.attendu("logs par combat", c.(map[string]any)["log_count"], 4)
	}
}

func TestCORS(t *testing.T) {
	b := monter(t, nil)
	for origine, voulu := range map[string]string{"https://permis.example": "https://permis.example", "https://autre.example": ""} {
		for _, m := range []string{"OPTIONS", "GET"} {
			r := httptest.NewRequest(m, "/api/fights", nil)
			r.Header.Set("Origin", origine)
			r.Header.Set("Access-Control-Request-Method", "GET")
			w := httptest.NewRecorder()
			b.api.ServeHTTP(w, r)
			b.attendu(m+" "+origine, w.Header().Get("Access-Control-Allow-Origin"), voulu)
		}
	}
}

func TestMigrationRejouable(t *testing.T) {
	b := monter(t, nil)
	autre, err := openDatabase(context.Background(), b.config.DatabaseURL, b.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer autre.Close()
	if _, ok, _ := autre.checkToken(context.Background(), b.jeton); !ok {
		t.Error("données perdues à la réouverture")
	}
}
