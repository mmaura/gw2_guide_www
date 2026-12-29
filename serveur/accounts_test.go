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

const guildA = "AAAAAAAA-0000-0000-0000-000000000001"

// fakeGW2 mimics the official API: the sub-key "a.b.c" gives what the test
// has recorded under that name.
type fakeGW2 struct {
	sync.Mutex
	info, accounts map[string]map[string]any
	failure        int
	calls          int
}

func (g *fakeGW2) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.Lock()
	defer g.Unlock()
	g.calls++
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	source := map[string]map[string]map[string]any{"/v2/tokeninfo": g.info, "/v2/account": g.accounts}[r.URL.Path]
	v, known := source[key]
	switch {
	case g.failure != 0:
		w.WriteHeader(g.failure)
	case strings.Contains(r.URL.String(), key) || !known:
		w.WriteHeader(401)
		w.Write([]byte(`{"text":"Invalid access token"}`))
	default:
		json.NewEncoder(w).Encode(v)
	}
}

type accountBench struct {
	*bench
	gw2       *fakeGW2
	logOutput *bytes.Buffer
	smtp      *fakeSMTP
	n         int
	sites     map[string]string // site session of each verified player, by GW2 id
}

func mountAccounts(t *testing.T, configure func(*Config)) *accountBench {
	g := &fakeGW2{info: map[string]map[string]any{}, accounts: map[string]map[string]any{}}
	s := httptest.NewServer(g)
	t.Cleanup(s.Close)
	mailbox, smtpConfig := newFakeSMTP(t)
	b := mount(t, func(c *Config) {
		c.GW2API, c.SMTP = s.URL, smtpConfig
		if configure != nil {
			configure(c)
		}
	})
	logOutput := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(logOutput, nil)))
	return &accountBench{bench: b, gw2: g, logOutput: logOutput, smtp: mailbox, sites: map[string]string{}}
}

func (b *accountBench) post(path, token string, body any) (int, map[string]any) {
	b.Helper()
	j, _ := json.Marshal(body)
	return b.call("POST", path, token, j)
}

func (b *accountBench) challenge() (string, time.Time) {
	b.Helper()
	code, v := b.post("/api/challenges", "", nil)
	b.expect("challenge", code, 200)
	fin, _ := time.Parse(time.RFC3339, v["expires_at"].(string))
	return v["challenge"].(string), fin
}

// subtoken builds a compliant sub-key, which "change" can spoil.
func (b *accountBench) subtoken(challenge string, fin time.Time, id, name string, guilds any, change func(map[string]any)) string {
	b.n++
	key := fmt.Sprintf("entete%d.corps.signature", b.n)
	info := map[string]any{"type": "Subtoken", "permissions": []string{"account"}, "urls": challengeURLs(challenge),
		"issued_at": time.Now().UTC().Format(time.RFC3339), "expires_at": fin.UTC().Format(time.RFC3339)}
	if change != nil {
		change(info)
	}
	b.gw2.Lock()
	b.gw2.info[key] = info
	b.gw2.accounts[key] = map[string]any{"id": id, "name": name, "guilds": guilds}
	b.gw2.Unlock()
	return key
}

// request asks for a verified account, proving the GW2 account with a sub-key.
func (b *accountBench) request(id, name, email string, guilds ...string) (int, map[string]any) {
	b.Helper()
	challenge, fin := b.challenge()
	return b.post("/api/email-links", "", map[string]string{"email": email, "challenge": challenge, "subtoken": b.subtoken(challenge, fin, id, name, guildList(guilds), nil)})
}

// guildList tells "no guild", an empty list, from a missing list.
func guildList(guilds []string) []string { return append([]string{}, guilds...) }

// prove proves the guilds of a player again, with the session opened by "player".
func (b *accountBench) prove(id, name string, guilds ...string) (int, map[string]any) {
	b.Helper()
	challenge, fin := b.challenge()
	return b.post("/api/membership", b.sites[id], map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, id, name, guildList(guilds), nil)})
}

func (b *accountBench) scan(query string, args ...any) (s string) {
	b.Helper()
	if err := b.db.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		b.Fatal(err)
	}
	return
}

func (b *accountBench) createPairingCode(site, device string) string {
	b.Helper()
	_, v := b.post("/api/pairings", site, nil)
	code, e := b.post("/api/pairings/exchange", "", map[string]any{"code": v["code"], "device_name": device})
	b.expect("exchange", code, 201)
	return fmt.Sprint(e["token"])
}

func TestAccountIdentity(t *testing.T) {
	b := mountAccounts(t, nil)
	b.internalAPI().emailLimit.number = 100
	request := func(id, name string) {
		b.Helper()
		code, v := b.request(id, name, "un@exemple.test", "other", strings.ToLower(guildA), guildA)
		b.expect("request of "+name, fmt.Sprint(code, v), "202 map[requested:true]") // no token
	}
	request("id-1", "Un.1111")
	b.expect("every guild, once", b.scan("SELECT string_agg(guild_id, ' ' ORDER BY guild_id) FROM account_guilds WHERE account_id <> $1", b.account), guildA+" OTHER")

	// Name changed: same account. Name taken over by another account: allowed.
	request("ID-1", "Nouveau.2222")
	request("id-2", "Un.1111")
	b.expect("accounts", b.scan("SELECT count(*)::text FROM accounts WHERE name IN ('Nouveau.2222', 'Un.1111')"), "2")
	request("id-3", "Nouveau.2222") // id-1 has not been read again yet
	b.expect("name taken over", b.scan("SELECT count(*)::text FROM accounts WHERE name IS NULL"), "1")
	b.expect("no token created", b.scan("SELECT count(*)::text FROM tokens WHERE account_id <> $1", b.account), "0")

	b.internalAPI().mailer.Wait()
	if s := b.logOutput.String(); strings.Contains(s, "signature") || strings.Contains(s, "gw2h_") || strings.Contains(s, "1111") {
		t.Error("sensitive data in the log")
	}
	b.exec("UPDATE tokens SET expires_at = now() - interval '1 second'")
	code, _ := b.call("GET", "/api/account", b.token, nil)
	b.expect("expired token", code, 401)
}

// Both routes that take a proof refuse the same ones.
func TestProofRefused(t *testing.T) {
	for route, success := range map[string]int{"/api/email-links": 202, "/api/membership": 200} {
		t.Run(route, func(t *testing.T) { proofRefused(t, route, success) })
	}
}

func proofRefused(t *testing.T, route string, success int) {
	b := mountAccounts(t, nil)
	session := ""
	if route == "/api/membership" {
		session = b.player("id-1", "Un.1111", "un@exemple.test")
	}
	post := func(body map[string]string) (int, map[string]any) {
		b.Helper()
		if session == "" {
			body["email"] = "un@exemple.test"
		}
		return b.post(route, session, body)
	}
	refuse := func(what string, status int, name string, body map[string]string) {
		b.Helper()
		code, v := post(body)
		b.expect(what, fmt.Sprint(code, v["code"]), fmt.Sprint(status, name))
	}
	ok := []string{guildA}

	challenge, _ := b.challenge()
	calls := b.gw2.calls
	refuse("main key", 403, "invalid_subtoken", map[string]string{"challenge": challenge,
		"subtoken": "AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAAAAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA"})
	refuse("without proof", 403, "invalid_subtoken", map[string]string{})
	b.expect("main key never sent", b.gw2.calls, calls)

	for what, change := range map[string]func(map[string]any){
		"APIKey type":          func(i map[string]any) { i["type"] = "APIKey" },
		"too many permissions": func(i map[string]any) { i["permissions"] = []string{"account", "wallet"} },
		"no url restriction":   func(i map[string]any) { delete(i, "urls") },
		"another challenge":    func(i map[string]any) { i["urls"] = challengeURLs("autre") },
		"extra url":            func(i map[string]any) { i["urls"] = append(i["urls"].([]string), "/v2/characters") },
		"too long":             func(i map[string]any) { i["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339) },
		"no expiry":            func(i map[string]any) { delete(i, "expires_at") },
		"old":                  func(i map[string]any) { i["issued_at"] = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) },
	} {
		challenge, fin := b.challenge()
		refuse(what, 403, "invalid_subtoken", map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, "id-1", "Un.1111", ok, change)})
	}
	challenge, _ = b.challenge()
	refuse("unknown sub-key", 403, "invalid_subtoken", map[string]string{"challenge": challenge, "subtoken": "x.y.z"})

	challenge, fin := b.challenge()
	good := map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, "id-1", "Un.1111", ok, nil)}
	code, _ := post(good)
	b.expect("good sub-key", code, success)
	refuse("replay", 403, "invalid_challenge", good)
	challenge, fin = b.challenge()
	refuse("replay with another challenge", 403, "invalid_subtoken", map[string]string{"challenge": challenge, "subtoken": good["subtoken"]})
	challenge, fin = b.challenge()
	b.exec("UPDATE challenges SET expires_at = now() - interval '1 second'")
	refuse("expired challenge", 403, "invalid_challenge", map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, "id-1", "Un.1111", ok, nil)})
	refuse("made-up challenge", 403, "invalid_challenge", map[string]string{"challenge": "x", "subtoken": "x.y.z"})
	code, _ = b.call("POST", route, session, []byte("{"))
	b.expect("truncated JSON", code, 400)

	b.gw2.failure = 503
	challenge, fin = b.challenge()
	refuse("API down", 502, "gw2_unavailable", map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, "id-1", "Un.1111", ok, nil)})
}

// Leaving every guild takes nothing away.
func TestLeavingGuilds(t *testing.T) {
	b := mountAccounts(t, nil)
	profile := b.player("id-1", "Un.1111", "un@exemple.test")
	pc := b.createPairingCode(profile, "PC")
	third := b.player("id-2", "Deux.2222", "deux@exemple.test")

	// Answer without a list of guilds: an error, but no access removed.
	challenge, fin := b.challenge()
	code, _ := b.post("/api/membership", profile, map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, "id-1", "Un.1111", nil, nil)})
	b.expect("incomplete account", code, 502)
	code, _ = b.call("GET", "/api/assignments", profile, nil)
	b.expect("access kept", code, 200)

	code, v := b.prove("id-1", "Un.1111")
	b.expect("guild left", fmt.Sprint(code, v["guild_count"]), "200 0")
	code, _ = b.call("POST", "/api/logs", pc, []byte("EVTC1"))
	b.expect("device kept", code, 202)
	code, _ = b.call("GET", "/api/assignments", third, nil)
	b.expect("other player untouched", code, 200)

	code, v = b.call("GET", "/api/account", profile, nil)
	b.expect("profile kept", fmt.Sprint(code, v["guild_count"], v["email"]), "200 0un@exemple.test")
	for route, wanted := range map[string]int{"GET /api/assignments": 200, "POST /api/logs": 202, "POST /api/pairings": 201} {
		m, path, _ := strings.Cut(route, " ")
		code, _ = b.call(m, path, profile, []byte("EVTC2"))
		b.expect(route+" after leaving", code, wanted)
	}
	code, _ = b.call("GET", "/api/fights", profile, nil)
	b.expect("reading after leaving", code, 200)
}

func TestPairing(t *testing.T) {
	b := mountAccounts(t, nil)
	site := b.player("id-1", "Un.1111", "un@exemple.test")
	other := b.player("id-2", "Deux.2222", "deux@exemple.test")
	newCode := func() string {
		_, v := b.post("/api/pairings", site, nil)
		return fmt.Sprint(v["code"])
	}
	previewPairing := func(code string) string {
		c, v := b.post("/api/pairings/preview", "", map[string]string{"code": code})
		return fmt.Sprint(c, v["account_name"])
	}
	exchangePairingCode := func(code, name string) (int, map[string]any) {
		return b.post("/api/pairings/exchange", "", map[string]string{"code": code, "device_name": name})
	}

	code := newCode()
	b.expect("preview", previewPairing(code), "200Un.1111")
	b.expect("preview, without consuming", previewPairing(code), "200Un.1111")
	c, _ := exchangePairingCode(code, "")
	b.expect("without a name", c, 400)
	c, _ = exchangePairingCode(code, "a\x1bb")
	b.expect("name with invisible characters", c, 400)
	c, v := exchangePairingCode(code, " PC du salon ")
	b.expect("exchange", fmt.Sprint(c, v["account_name"], v["scopes"]), "201Un.1111[upload]")
	pc := fmt.Sprint(v["token"])
	c, _ = exchangePairingCode(code, "PC")
	b.expect("code reused", c, 403)
	b.expect("preview after use", previewPairing(code), "403 <nil>")

	code = newCode()
	b.exec("UPDATE pairing_codes SET expires_at = now() - interval '1 second'")
	b.expect("preview of an expired code", previewPairing(code), "403 <nil>")
	c, _ = exchangePairingCode(code, "PC")
	b.expect("expired code", c, 403)

	// Scopes: the device uploads and follows its logs, nothing else.
	c, v = b.call("POST", "/api/logs", pc, []byte("EVTC1"))
	b.expect("upload by the device", c, 202)
	c, _ = b.call("GET", fmt.Sprintf("/api/logs/%v", v["id"]), pc, nil)
	b.expect("follow-up of its log", c, 200)
	id := b.send("2")
	c, _ = b.call("GET", "/api/logs/"+id, pc, nil)
	b.expect("someone else's log", c, 404)
	for _, route := range []string{
		"GET /api/tokens", "DELETE /api/tokens/1", "POST /api/pairings", "POST /api/membership", "GET /api/account", "PUT /api/password",
		"GET /api/vault", "PUT /api/vault", "DELETE /api/vault", "POST /api/account/deletion", "GET /api/assignments", "POST /api/assignments"} {
		m, path, _ := strings.Cut(route, " ")
		c, _ = b.call(m, path, pc, nil)
		b.expect(route+" by the device", c, 403)
		c, _ = b.call(m, path, "", nil)
		b.expect(route+" without a token", c, 401)
	}

	// List and revocation: each their own.
	_, v = b.call("GET", "/api/tokens", site, nil)
	list := v["tokens"].([]any)
	b.expect("list", len(list), 2)
	device := list[1].(map[string]any)
	b.expect("listed device", fmt.Sprint(device["kind"], device["name"], device["current"]), "devicePC du salonfalse")
	path := fmt.Sprintf("/api/tokens/%v", device["id"])
	c, _ = b.call("DELETE", path, other, nil)
	b.expect("revoked by someone else", c, 404)
	c, _ = b.call("DELETE", path, site, nil)
	b.expect("revoked by its owner", c, 200)
	c, _ = b.call("POST", "/api/logs", pc, []byte("EVTC3"))
	b.expect("revoked device", c, 401)

	// An accepted upload extends the device that sent it, and no other.
	b.createPairingCode(site, "PC 3")
	pc2 := b.createPairingCode(site, "PC 2")
	b.exec("UPDATE tokens SET expires_at = now() + interval '1 minute' WHERE kind = 'device'")
	b.prove("id-1", "Un.1111", guildA)
	c, _ = b.call("POST", "/api/logs", pc2, []byte("not a log"))
	b.expect("refused upload", c, 422)
	extended := func() (n int) {
		b.db.QueryRow(context.Background(), "SELECT count(*) FROM tokens WHERE kind = 'device' AND expires_at > now() + interval '47 hours'").Scan(&n)
		return
	}
	b.expect("neither a proof nor a refused upload extends", extended(), 0)
	c, _ = b.call("POST", "/api/logs", pc2, []byte("EVTC4"))
	b.expect("upload", c, 202)
	b.expect("extended", extended(), 1)
	b.exec("UPDATE tokens SET expires_at = now() + interval '1 minute' WHERE kind = 'device'")
	c, _ = b.call("POST", "/api/logs", pc2, []byte("EVTC4"))
	b.expect("extended by a known log too", fmt.Sprint(c, extended()), "200 1")

	// Site session closed: its pending code is worth nothing any more.
	code = newCode()
	b.exec("UPDATE tokens SET revoked_at = now() WHERE kind = 'password'")
	b.expect("preview, closed session", previewPairing(code), "403 <nil>")
	c, _ = exchangePairingCode(code, "PC")
	b.expect("exchange, closed session", c, 403)
}

func TestSimultaneousUses(t *testing.T) {
	b := mountAccounts(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	site := b.player("id-1", "Un.1111", "un@exemple.test")
	_, v := b.post("/api/pairings", site, nil)
	challenge, fin := b.challenge()
	requests := map[string]map[string]any{
		"/api/pairings/exchange": {"code": v["code"], "device_name": "PC"},
		"/api/email-links":       {"email": "deux@exemple.test", "challenge": challenge, "subtoken": b.subtoken(challenge, fin, "id-2", "Deux.2222", []string{guildA}, nil)},
	}
	for path, body := range requests {
		var g sync.WaitGroup
		var m sync.Mutex
		codes := map[int]int{}
		for range 10 {
			g.Go(func() {
				c, _ := b.post(path, "", body)
				m.Lock()
				codes[c]++
				m.Unlock()
			})
		}
		g.Wait()
		success := map[string]int{"/api/pairings/exchange": 201, "/api/email-links": 202}[path]
		b.expect(path, fmt.Sprint(codes), fmt.Sprintf("map[%d:1 403:9]", success))
	}
}

func TestLimitPerAddress(t *testing.T) {
	b := mountAccounts(t, func(c *Config) { c.RequestsPerIP = 2 })
	b.challenge()
	b.challenge()
	code, v := b.post("/api/challenges", "", nil)
	b.expect("3rd request", fmt.Sprint(code, v["code"]), "429rate_limited")

	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct{ remote, forwarded, want string }{
		{"192.0.2.1:1", "203.0.113.9", "192.0.2.1"}, // not a proxy: header ignored
		{"10.0.0.1:1", "198.51.100.7, 203.0.113.9, 10.0.0.2", "203.0.113.9"},
		{"10.0.0.1:1", "", "10.0.0.1"},
		{"[2001:db8:1:2:3::4]:1", "", "2001:db8:1:2::/64"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		b.expect("address "+tc.remote, clientAddress(r, proxies), tc.want)
	}
}

func TestConfig(t *testing.T) {
	const password = "motdepasse-secret"
	t.Setenv("DATABASE_URL", "")
	if _, err := readConfig(); err == nil {
		t.Error("missing database accepted")
	}
	if _, err := openDatabase(context.Background(), "postgres://u:"+password+"@[mal:formee/", t.TempDir()); err == nil || strings.Contains(err.Error(), password) {
		t.Errorf("expected an error, without the password: %v", err)
	}
}
