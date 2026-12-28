package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

const guilde = "AAAAAAAA-0000-0000-0000-000000000001"

// faussGW2 imite l'API officielle : la sous-clé « a.b.c » donne ce que le test
// a enregistré sous ce nom.
type fausseGW2 struct {
	sync.Mutex
	infos, comptes map[string]map[string]any
	panne          int
	appels         int
}

func (g *fausseGW2) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.Lock()
	defer g.Unlock()
	g.appels++
	cle := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	source := map[string]map[string]map[string]any{"/v2/tokeninfo": g.infos, "/v2/account": g.comptes}[r.URL.Path]
	v, connu := source[cle]
	switch {
	case g.panne != 0:
		w.WriteHeader(g.panne)
	case strings.Contains(r.URL.String(), cle) || !connu:
		w.WriteHeader(401)
		w.Write([]byte(`{"text":"Invalid access token"}`))
	default:
		json.NewEncoder(w).Encode(v)
	}
}

type bancComptes struct {
	*banc
	gw2     *fausseGW2
	journal *bytes.Buffer
	smtp    *fauxSMTP
	n       int
	sites   map[string]string // site session of each verified player, by GW2 id
}

func monterComptes(t *testing.T, regler func(*Config)) *bancComptes {
	g := &fausseGW2{infos: map[string]map[string]any{}, comptes: map[string]map[string]any{}}
	s := httptest.NewServer(g)
	t.Cleanup(s.Close)
	courrier, reglages := nouveauFauxSMTP(t)
	b := monter(t, func(c *Config) {
		c.GW2API, c.SMTP = s.URL, reglages
		if regler != nil {
			regler(c)
		}
	})
	journal := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(journal, nil)))
	return &bancComptes{banc: b, gw2: g, journal: journal, smtp: courrier, sites: map[string]string{}}
}

func (b *bancComptes) poster(chemin, jeton string, corps any) (int, map[string]any) {
	b.Helper()
	j, _ := json.Marshal(corps)
	return b.appel("POST", chemin, jeton, j)
}

func (b *bancComptes) challenge() (string, time.Time) {
	b.Helper()
	code, v := b.poster("/api/challenges", "", nil)
	b.attendu("défi", code, 200)
	fin, _ := time.Parse(time.RFC3339, v["expires_at"].(string))
	return v["challenge"].(string), fin
}

// sousCle fabrique une sous-clé conforme, que « changer » peut fausser.
func (b *bancComptes) sousCle(challenge string, fin time.Time, id, nom string, guildes any, changer func(map[string]any)) string {
	b.n++
	cle := fmt.Sprintf("entete%d.corps.signature", b.n)
	info := map[string]any{"type": "Subtoken", "permissions": []string{"account"}, "urls": challengeURLs(challenge),
		"issued_at": time.Now().UTC().Format(time.RFC3339), "expires_at": fin.UTC().Format(time.RFC3339)}
	if changer != nil {
		changer(info)
	}
	b.gw2.Lock()
	b.gw2.infos[cle] = info
	b.gw2.comptes[cle] = map[string]any{"id": id, "name": nom, "guilds": guildes}
	b.gw2.Unlock()
	return cle
}

// request asks for a verified account, proving the GW2 account with a sub-key.
func (b *bancComptes) request(id, nom, courriel string, guildes ...string) (int, map[string]any) {
	b.Helper()
	challenge, fin := b.challenge()
	return b.poster("/api/email-links", "", map[string]string{"email": courriel, "challenge": challenge, "subtoken": b.sousCle(challenge, fin, id, nom, guildList(guildes), nil)})
}

// guildList tells « no guild », an empty list, from a missing list.
func guildList(guilds []string) []string { return append([]string{}, guilds...) }

// prove proves the guilds of a player again, with the session opened by « joueur ».
func (b *bancComptes) prove(id, nom string, guildes ...string) (int, map[string]any) {
	b.Helper()
	challenge, fin := b.challenge()
	return b.poster("/api/membership", b.sites[id], map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, id, nom, guildList(guildes), nil)})
}

func (b *bancComptes) scan(requete string, args ...any) (s string) {
	b.Helper()
	if err := b.base.QueryRow(context.Background(), requete, args...).Scan(&s); err != nil {
		b.Fatal(err)
	}
	return
}

func (b *bancComptes) createPairingCode(site, appareil string) string {
	b.Helper()
	_, v := b.poster("/api/pairings", site, nil)
	code, e := b.poster("/api/pairings/exchange", "", map[string]any{"code": v["code"], "device_name": appareil})
	b.attendu("échange", code, 201)
	return fmt.Sprint(e["token"])
}

func TestAccountIdentity(t *testing.T) {
	b := monterComptes(t, nil)
	b.interne().emailLimit.number = 100
	request := func(id, nom string) {
		b.Helper()
		code, v := b.request(id, nom, "un@exemple.test", "other", strings.ToLower(guilde), guilde)
		b.attendu("demande de "+nom, fmt.Sprint(code, v), "202 map[requested:true]") // no token
	}
	request("id-1", "Un.1111")
	b.attendu("every guild, once", b.scan("SELECT string_agg(guild_id, ' ' ORDER BY guild_id) FROM account_guilds WHERE account_id <> $1", b.account), guilde+" OTHER")

	// Nom changé : même compte. Nom repris par un autre compte : permis.
	request("ID-1", "Nouveau.2222")
	request("id-2", "Un.1111")
	b.attendu("comptes", b.scan("SELECT count(*)::text FROM accounts WHERE name IN ('Nouveau.2222', 'Un.1111')"), "2")
	request("id-3", "Nouveau.2222") // id-1 n'a pas encore été relu
	b.attendu("nom repris", b.scan("SELECT count(*)::text FROM accounts WHERE name IS NULL"), "1")
	b.attendu("aucun jeton créé", b.scan("SELECT count(*)::text FROM tokens WHERE account_id <> $1", b.account), "0")

	b.interne().mailer.Wait()
	if s := b.journal.String(); strings.Contains(s, "signature") || strings.Contains(s, "gw2h_") || strings.Contains(s, "1111") {
		t.Error("donnée sensible dans le journal")
	}
	b.sql("UPDATE tokens SET expires_at = now() - interval '1 second'")
	code, _ := b.appel("GET", "/api/account", b.jeton, nil)
	b.attendu("jeton expiré", code, 401)
}

// Both routes that take a proof refuse the same ones.
func TestProofRefused(t *testing.T) {
	for route, success := range map[string]int{"/api/email-links": 202, "/api/membership": 200} {
		t.Run(route, func(t *testing.T) { proofRefused(t, route, success) })
	}
}

func proofRefused(t *testing.T, route string, success int) {
	b := monterComptes(t, nil)
	session := ""
	if route == "/api/membership" {
		session = b.joueur("id-1", "Un.1111", "un@exemple.test")
	}
	post := func(corps map[string]string) (int, map[string]any) {
		b.Helper()
		if session == "" {
			corps["email"] = "un@exemple.test"
		}
		return b.poster(route, session, corps)
	}
	refuser := func(quoi string, statut int, nom string, corps map[string]string) {
		b.Helper()
		code, v := post(corps)
		b.attendu(quoi, fmt.Sprint(code, v["code"]), fmt.Sprint(statut, nom))
	}
	ok := []string{guilde}

	challenge, _ := b.challenge()
	appels := b.gw2.appels
	refuser("clé principale", 403, "invalid_subtoken", map[string]string{"challenge": challenge,
		"subtoken": "AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAAAAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA"})
	refuser("sans preuve", 403, "invalid_subtoken", map[string]string{})
	b.attendu("clé principale jamais transmise", b.gw2.appels, appels)

	for quoi, changer := range map[string]func(map[string]any){
		"type APIKey":        func(i map[string]any) { i["type"] = "APIKey" },
		"trop de droits":     func(i map[string]any) { i["permissions"] = []string{"account", "wallet"} },
		"sans limite d'urls": func(i map[string]any) { delete(i, "urls") },
		"autre défi":         func(i map[string]any) { i["urls"] = challengeURLs("autre") },
		"url en trop":        func(i map[string]any) { i["urls"] = append(i["urls"].([]string), "/v2/characters") },
		"trop longue":        func(i map[string]any) { i["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339) },
		"sans fin":           func(i map[string]any) { delete(i, "expires_at") },
		"ancienne":           func(i map[string]any) { i["issued_at"] = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) },
	} {
		challenge, fin := b.challenge()
		refuser(quoi, 403, "invalid_subtoken", map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, "id-1", "Un.1111", ok, changer)})
	}
	challenge, _ = b.challenge()
	refuser("sous-clé inconnue", 403, "invalid_subtoken", map[string]string{"challenge": challenge, "subtoken": "x.y.z"})

	challenge, fin := b.challenge()
	bonne := map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, "id-1", "Un.1111", ok, nil)}
	code, _ := post(bonne)
	b.attendu("bonne sous-clé", code, success)
	refuser("rejeu", 403, "invalid_challenge", bonne)
	challenge, fin = b.challenge()
	refuser("rejeu avec un autre défi", 403, "invalid_subtoken", map[string]string{"challenge": challenge, "subtoken": bonne["subtoken"]})
	challenge, fin = b.challenge()
	b.sql("UPDATE challenges SET expires_at = now() - interval '1 second'")
	refuser("défi expiré", 403, "invalid_challenge", map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, "id-1", "Un.1111", ok, nil)})
	refuser("défi inventé", 403, "invalid_challenge", map[string]string{"challenge": "x", "subtoken": "x.y.z"})
	code, _ = b.appel("POST", route, session, []byte("{"))
	b.attendu("JSON coupé", code, 400)

	b.gw2.panne = 503
	challenge, fin = b.challenge()
	refuser("API en panne", 502, "gw2_unavailable", map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, "id-1", "Un.1111", ok, nil)})
}

// Leaving every guild takes nothing away.
func TestGuilde(t *testing.T) {
	b := monterComptes(t, nil)
	profile := b.joueur("id-1", "Un.1111", "un@exemple.test")
	pc := b.createPairingCode(profile, "PC")
	tiers := b.joueur("id-2", "Deux.2222", "deux@exemple.test")

	// Réponse sans liste de guildes : erreur, mais aucun accès retiré.
	challenge, fin := b.challenge()
	code, _ := b.poster("/api/membership", profile, map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, "id-1", "Un.1111", nil, nil)})
	b.attendu("compte incomplet", code, 502)
	code, _ = b.appel("GET", "/api/assignments", profile, nil)
	b.attendu("accès gardé", code, 200)

	code, v := b.prove("id-1", "Un.1111")
	b.attendu("guilde quittée", fmt.Sprint(code, v["guild_count"]), "200 0")
	code, _ = b.appel("POST", "/api/logs", pc, []byte("EVTC1"))
	b.attendu("device kept", code, 202)
	code, _ = b.appel("GET", "/api/assignments", tiers, nil)
	b.attendu("autre joueur intact", code, 200)

	code, v = b.appel("GET", "/api/account", profile, nil)
	b.attendu("profil gardé", fmt.Sprint(code, v["guild_count"], v["email"]), "200 0un@exemple.test")
	for route, wanted := range map[string]int{"GET /api/assignments": 200, "POST /api/logs": 202, "POST /api/pairings": 201} {
		m, chemin, _ := strings.Cut(route, " ")
		code, _ = b.appel(m, chemin, profile, []byte("EVTC2"))
		b.attendu(route+" après le départ", code, wanted)
	}
	code, _ = b.appel("GET", "/api/fights", profile, nil)
	b.attendu("lecture après le départ", code, 200)
}

func TestAssociation(t *testing.T) {
	b := monterComptes(t, nil)
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	autre := b.joueur("id-2", "Deux.2222", "deux@exemple.test")
	demander := func() string {
		_, v := b.poster("/api/pairings", site, nil)
		return fmt.Sprint(v["code"])
	}
	previewPairing := func(code string) string {
		c, v := b.poster("/api/pairings/preview", "", map[string]string{"code": code})
		return fmt.Sprint(c, v["account_name"])
	}
	exchangePairingCode := func(code, nom string) (int, map[string]any) {
		return b.poster("/api/pairings/exchange", "", map[string]string{"code": code, "device_name": nom})
	}

	code := demander()
	b.attendu("aperçu", previewPairing(code), "200Un.1111")
	b.attendu("aperçu, sans consommer", previewPairing(code), "200Un.1111")
	c, _ := exchangePairingCode(code, "")
	b.attendu("sans nom", c, 400)
	c, _ = exchangePairingCode(code, "a\x1bb")
	b.attendu("nom à caractères invisibles", c, 400)
	c, v := exchangePairingCode(code, " PC du salon ")
	b.attendu("échange", fmt.Sprint(c, v["account_name"], v["scopes"]), "201Un.1111[upload]")
	pc := fmt.Sprint(v["token"])
	c, _ = exchangePairingCode(code, "PC")
	b.attendu("code réutilisé", c, 403)
	b.attendu("aperçu après usage", previewPairing(code), "403 <nil>")

	code = demander()
	b.sql("UPDATE pairing_codes SET expires_at = now() - interval '1 second'")
	b.attendu("aperçu d'un code expiré", previewPairing(code), "403 <nil>")
	c, _ = exchangePairingCode(code, "PC")
	b.attendu("code expiré", c, 403)

	// Portées : l'appareil envoie et suit ses logs, rien d'autre.
	c, v = b.appel("POST", "/api/logs", pc, []byte("EVTC1"))
	b.attendu("envoi par l'appareil", c, 202)
	c, _ = b.appel("GET", fmt.Sprintf("/api/logs/%v", v["id"]), pc, nil)
	b.attendu("suivi de son log", c, 200)
	id := b.envoyer("2")
	c, _ = b.appel("GET", "/api/logs/"+id, pc, nil)
	b.attendu("log d'un autre", c, 404)
	for _, route := range []string{
		"GET /api/tokens", "DELETE /api/tokens/1", "POST /api/pairings", "POST /api/membership", "GET /api/account", "PUT /api/password",
		"GET /api/vault", "PUT /api/vault", "DELETE /api/vault", "POST /api/account/deletion", "GET /api/assignments", "POST /api/assignments"} {
		m, chemin, _ := strings.Cut(route, " ")
		c, _ = b.appel(m, chemin, pc, nil)
		b.attendu(route+" par l'appareil", c, 403)
		c, _ = b.appel(m, chemin, "", nil)
		b.attendu(route+" sans jeton", c, 401)
	}

	// Liste et révocation : chacun les siens.
	_, v = b.appel("GET", "/api/tokens", site, nil)
	liste := v["tokens"].([]any)
	b.attendu("liste", len(liste), 2)
	appareil := liste[1].(map[string]any)
	b.attendu("appareil listé", fmt.Sprint(appareil["kind"], appareil["name"], appareil["current"]), "devicePC du salonfalse")
	chemin := fmt.Sprintf("/api/tokens/%v", appareil["id"])
	c, _ = b.appel("DELETE", chemin, autre, nil)
	b.attendu("révoqué par un autre", c, 404)
	c, _ = b.appel("DELETE", chemin, site, nil)
	b.attendu("révoqué par son propriétaire", c, 200)
	c, _ = b.appel("POST", "/api/logs", pc, []byte("EVTC3"))
	b.attendu("appareil révoqué", c, 401)

	// An accepted upload extends the device that sent it, and no other.
	b.createPairingCode(site, "PC 3")
	pc2 := b.createPairingCode(site, "PC 2")
	b.sql("UPDATE tokens SET expires_at = now() + interval '1 minute' WHERE kind = 'device'")
	b.prove("id-1", "Un.1111", guilde)
	c, _ = b.appel("POST", "/api/logs", pc2, []byte("not a log"))
	b.attendu("refused upload", c, 422)
	extended := func() (n int) {
		b.base.QueryRow(context.Background(), "SELECT count(*) FROM tokens WHERE kind = 'device' AND expires_at > now() + interval '47 hours'").Scan(&n)
		return
	}
	b.attendu("neither a proof nor a refused upload extends", extended(), 0)
	c, _ = b.appel("POST", "/api/logs", pc2, []byte("EVTC4"))
	b.attendu("upload", c, 202)
	b.attendu("extended", extended(), 1)
	b.sql("UPDATE tokens SET expires_at = now() + interval '1 minute' WHERE kind = 'device'")
	c, _ = b.appel("POST", "/api/logs", pc2, []byte("EVTC4"))
	b.attendu("extended by a known log too", fmt.Sprint(c, extended()), "200 1")

	// Session du site fermée : son code en attente ne vaut plus rien.
	code = demander()
	b.sql("UPDATE tokens SET revoked_at = now() WHERE kind = 'password'")
	b.attendu("aperçu, session fermée", previewPairing(code), "403 <nil>")
	c, _ = exchangePairingCode(code, "PC")
	b.attendu("échange, session fermée", c, 403)
}

func TestUsagesSimultanes(t *testing.T) {
	b := monterComptes(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	_, v := b.poster("/api/pairings", site, nil)
	challenge, fin := b.challenge()
	demandes := map[string]map[string]any{
		"/api/pairings/exchange": {"code": v["code"], "device_name": "PC"},
		"/api/email-links":       {"email": "deux@exemple.test", "challenge": challenge, "subtoken": b.sousCle(challenge, fin, "id-2", "Deux.2222", []string{guilde}, nil)},
	}
	for chemin, corps := range demandes {
		var g sync.WaitGroup
		var m sync.Mutex
		codes := map[int]int{}
		for range 10 {
			g.Go(func() {
				c, _ := b.poster(chemin, "", corps)
				m.Lock()
				codes[c]++
				m.Unlock()
			})
		}
		g.Wait()
		success := map[string]int{"/api/pairings/exchange": 201, "/api/email-links": 202}[chemin]
		b.attendu(chemin, fmt.Sprint(codes), fmt.Sprintf("map[%d:1 403:9]", success))
	}
}

func TestLimiteParAdresse(t *testing.T) {
	b := monterComptes(t, func(c *Config) { c.RequestsPerIP = 2 })
	b.challenge()
	b.challenge()
	code, v := b.poster("/api/challenges", "", nil)
	b.attendu("3e demande", fmt.Sprint(code, v["code"]), "429rate_limited")

	proxys := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, cas := range []struct{ distant, transmis, voulu string }{
		{"192.0.2.1:1", "203.0.113.9", "192.0.2.1"}, // pas un proxy : en-tête ignoré
		{"10.0.0.1:1", "198.51.100.7, 203.0.113.9, 10.0.0.2", "203.0.113.9"},
		{"10.0.0.1:1", "", "10.0.0.1"},
		{"[2001:db8:1:2:3::4]:1", "", "2001:db8:1:2::/64"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = cas.distant
		if cas.transmis != "" {
			r.Header.Set("X-Forwarded-For", cas.transmis)
		}
		b.attendu("adresse "+cas.distant, clientAddress(r, proxys), cas.voulu)
	}
}

func TestConfig(t *testing.T) {
	const mdp = "motdepasse-secret"
	t.Setenv("DATABASE_URL", "")
	if _, err := readConfig(); err == nil {
		t.Error("base manquante acceptée")
	}
	if _, err := openDatabase(context.Background(), "postgres://u:"+mdp+"@[mal:formee/", t.TempDir()); err == nil || strings.Contains(err.Error(), mdp) {
		t.Errorf("erreur attendue, sans mot de passe : %v", err)
	}
}
